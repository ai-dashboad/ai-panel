package service

import (
	"crypto/subtle"
	"net/http"
	"strconv"
	"time"

	"github.com/ai-dashboad/ai-panel/backend/app/system"
	"github.com/ai-dashboad/ai-panel/backend/internal/data"
	bizerr "github.com/ai-dashboad/ai-panel/backend/pkg/errors"
	mw "github.com/ai-dashboad/ai-panel/backend/pkg/middleware"
	"github.com/ai-dashboad/ai-panel/backend/pkg/response"
)

// QR login. Owner: auth-alt.
//
// The screen that wants to sign in (requester) creates a code and gets a separate pollToken; only
// the holder of pollToken can read the outcome. A signed-in device (approver) scans the code,
// then approves or denies. State machine:
//
//	pending --scan--> scanned --approve--> approved --poll (once)--> consumed
//	                         \--deny-----> denied
//	pending|scanned --time--> expired
//
// Approving requires the SAME user that scanned (scan binds user_id), so a code cannot be
// approved by someone who never saw the requester's device info. The session is minted for the
// approver's user via finishLogin(..., "qr"); the approver's token is never exposed.

const (
	qrTTL         = 2 * time.Minute
	qrApprovedTTL = 30 * time.Second // how long the requester has to collect an approved login

	qrPending  = "pending"
	qrScanned  = "scanned"
	qrApproved = "approved"
	qrDenied   = "denied"
	qrExpired  = "expired"
	qrConsumed = "consumed"
)

func (s *UserService) qrCreate(w http.ResponseWriter, r *http.Request) {
	if !system.QrLoginEnabled(s.DB) {
		response.WriteFail(w, 200, bizerr.Forbidden, "QR login is disabled")
		return
	}
	if altBlockedInDemo(w) {
		return
	}
	ip := altClientIP(r)
	if !altRateLimit(w, r, "qr:create:"+ip, 10) {
		return
	}
	code, err1 := randToken(32)
	poll, err2 := randToken(32)
	if err1 != nil || err2 != nil {
		altFail(w, bizerr.InternalError, "Internal error")
		return
	}
	ua := data.ClipString(r.UserAgent(), 255)
	browser, osName := altParseUA(ua)
	now := time.Now()
	// opportunistic cleanup of long-dead rows
	_ = s.DB.Where("expires_at < ?", now.Add(-time.Hour)).Delete(&data.QRLogin{}).Error
	row := data.QRLogin{
		CodeHash: hashToken(code), PollHash: hashToken(poll), State: qrPending,
		ReqIP: ip, ReqUA: ua, ReqBrowser: browser, ReqOS: osName,
		ExpiresAt: now.Add(qrTTL), CreatedAt: now, UpdatedAt: now,
	}
	if err := s.DB.Create(&row).Error; err != nil {
		altFail(w, bizerr.InternalError, "Internal error")
		return
	}
	altOK(w, map[string]any{
		"code":      code,
		"pollToken": poll,
		"qrUrl":     altBaseURL(r) + "/qr-login?code=" + code,
		"expiresAt": row.ExpiresAt.UTC().Format(time.RFC3339),
	})
}

// loadQR finds a code; the bool reports "exists".
func (s *UserService) loadQR(code string) (data.QRLogin, bool) {
	var row data.QRLogin
	if code == "" || len(code) > 128 {
		return row, false
	}
	if err := s.DB.Where("code_hash = ?", hashToken(code)).First(&row).Error; err != nil {
		return row, false
	}
	return row, true
}

// effectiveQRState folds time into the stored state.
func effectiveQRState(row data.QRLogin, now time.Time) string {
	switch row.State {
	case qrPending, qrScanned, qrApproved:
		if now.After(row.ExpiresAt) {
			return qrExpired
		}
	case qrConsumed:
		return qrExpired
	}
	return row.State
}

func qrDevice(row data.QRLogin) map[string]any {
	return map[string]any{"browser": row.ReqBrowser, "os": row.ReqOS, "ip": row.ReqIP}
}

func (s *UserService) qrStatus(w http.ResponseWriter, r *http.Request) {
	code := r.URL.Query().Get("code")
	poll := r.URL.Query().Get("pollToken")
	// A wrong code and a wrong pollToken are indistinguishable from an expired one.
	gone := func() { altOK(w, map[string]any{"state": qrExpired}) }
	if code == "" || poll == "" || len(code) > 128 || len(poll) > 128 {
		gone() // malformed: nothing to look up, nothing to limit
		return
	}
	// ~30 polls/min per screen at the 2 s interval; allow headroom and NAT sharing.
	if !altRateLimit(w, r, "qr:status:"+altClientIP(r), 240) {
		return
	}
	row, ok := s.loadQR(code)
	if !ok ||
		subtle.ConstantTimeCompare([]byte(row.PollHash), []byte(hashToken(poll))) != 1 {
		gone()
		return
	}
	if !altRateLimit(w, r, "qr:status:code:"+row.CodeHash[:16], 90) {
		return
	}
	switch st := effectiveQRState(row, time.Now()); st {
	case qrPending, qrScanned, qrDenied:
		altOK(w, map[string]any{"state": st, "device": qrDevice(row)})
	case qrApproved:
		// Collect once: only the request that flips approved -> consumed gets the session.
		res := s.DB.Model(&data.QRLogin{}).Where("id = ? AND state = ?", row.ID, qrApproved).
			Updates(map[string]any{"state": qrConsumed, "updated_at": time.Now()})
		if res.Error != nil || res.RowsAffected != 1 {
			gone()
			return
		}
		var u data.User
		if err := s.DB.First(&u, row.UserID).Error; err != nil {
			gone()
			return
		}
		buf := newBufferedResponse()
		s.finishLogin(buf, r, u, "qr")
		code, msg, d := buf.envelope()
		if code != bizerr.Success || d == nil {
			altFail(w, code, msg)
			return
		}
		buf.copyHeadersTo(w)
		d["state"] = qrApproved
		altOK(w, d)
	default:
		gone()
	}
}

type qrCodeReq struct {
	Code string `json:"code"`
}

func (s *UserService) qrScan(w http.ResponseWriter, r *http.Request) {
	if altBlockedInDemo(w) {
		return
	}
	uid, _ := mw.UserID(r.Context())
	if !altRateLimit(w, r, "qr:act:"+strconv.FormatInt(uid, 10), 30) {
		return
	}
	var req qrCodeReq
	if !altDecode(w, r, &req, 0) {
		return
	}
	row, ok := s.loadQR(req.Code)
	now := time.Now()
	if !ok || effectiveQRState(row, now) == qrExpired {
		altFail(w, bizerr.NotFound, "QR code is invalid or expired")
		return
	}
	switch row.State {
	case qrPending:
		res := s.DB.Model(&data.QRLogin{}).Where("id = ? AND state = ?", row.ID, qrPending).
			Updates(map[string]any{"state": qrScanned, "user_id": uid, "scan_ip": altClientIP(r), "updated_at": now})
		if res.Error != nil || res.RowsAffected != 1 {
			altFail(w, bizerr.Conflict, "QR code is already in use")
			return
		}
	case qrScanned:
		if row.UserID != uid { // someone else scanned it first
			altFail(w, bizerr.Conflict, "QR code is already in use")
			return
		}
	default:
		altFail(w, bizerr.Conflict, "QR code is no longer pending")
		return
	}
	dev := qrDevice(row)
	dev["createdAt"] = row.CreatedAt.UTC().Format(time.RFC3339)
	altOK(w, map[string]any{"device": dev})
}

func (s *UserService) qrApprove(w http.ResponseWriter, r *http.Request) { s.qrResolve(w, r, true) }
func (s *UserService) qrDeny(w http.ResponseWriter, r *http.Request)    { s.qrResolve(w, r, false) }

func (s *UserService) qrResolve(w http.ResponseWriter, r *http.Request, approve bool) {
	if altBlockedInDemo(w) {
		return
	}
	uid, _ := mw.UserID(r.Context())
	if !altRateLimit(w, r, "qr:act:"+strconv.FormatInt(uid, 10), 30) {
		return
	}
	var req qrCodeReq
	if !altDecode(w, r, &req, 0) {
		return
	}
	row, ok := s.loadQR(req.Code)
	now := time.Now()
	if !ok || effectiveQRState(row, now) == qrExpired {
		altFail(w, bizerr.NotFound, "QR code is invalid or expired")
		return
	}
	// Only the user that scanned it (state scanned, user_id bound at scan) may resolve it.
	if row.State != qrScanned || row.UserID != uid {
		altFail(w, bizerr.Forbidden, "Scan the code with this account first")
		return
	}
	upd := map[string]any{"updated_at": now}
	if approve {
		upd["state"] = qrApproved
		if floor := now.Add(qrApprovedTTL); row.ExpiresAt.Before(floor) {
			upd["expires_at"] = floor // leave the requester time to collect
		}
	} else {
		upd["state"] = qrDenied
	}
	res := s.DB.Model(&data.QRLogin{}).
		Where("id = ? AND state = ? AND user_id = ?", row.ID, qrScanned, uid).Updates(upd)
	if res.Error != nil || res.RowsAffected != 1 {
		altFail(w, bizerr.Conflict, "QR code is no longer pending")
		return
	}
	altOK(w, map[string]any{"ok": true})
}
