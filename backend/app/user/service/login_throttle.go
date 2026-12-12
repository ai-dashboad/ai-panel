package service

import (
	"context"
	"log/slog"
	"math/rand"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/ai-dashboad/ai-panel/backend/internal/data"
	bizerr "github.com/ai-dashboad/ai-panel/backend/pkg/errors"
	"github.com/ai-dashboad/ai-panel/backend/pkg/ratelimit"
	"github.com/ai-dashboad/ai-panel/backend/pkg/response"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Failure counting and lock-out.
//
// Counters live in table t_login_throttle (shared by every node that uses the same database, SQLite
// or PostgreSQL), keyed per lower-cased account ("a:"), per client IP ("i:") and, for the security
// settings re-authentication, per user ("r:"). A separate short-window attempt limiter
// (pkg/ratelimit, Redis-backed when AI_PANEL_REDIS_URL is set) caps raw request rate per IP; see
// guardRate. The limiter's window is a fixed 60 s, which is why the minutes-long lock needs
// durable counters instead.
//
// Rules:
//   - failures are counted for unknown accounts too (so locking does not reveal existence);
//   - requests that arrive while locked are refused and NOT counted (an attacker cannot extend the
//     lock of a victim by hammering it);
//   - a correct password is refused while locked;
//   - success clears the account counters, never the IP counter.

const (
	keyAcctPrefix   = "a:"
	keyIPPrefix     = "i:"
	keyReauthPrefix = "r:"
	keyForgotIP     = "f:"
	keyForgotMail   = "e:"
	forgotWindow    = time.Hour
)

// acctKey is the counter key of a typed account identifier (username or e-mail, case-insensitive).
func acctKey(ident string) string {
	return keyAcctPrefix + sha256Hex(strings.ToLower(strings.TrimSpace(ident)))
}

func ipKey(ip string) string { return keyIPPrefix + clipStr(ip, 64) }

func reauthKey(uid int64) string { return keyReauthPrefix + strconv.FormatInt(uid, 10) }

type throttleView struct {
	Fails       int
	LockedUntil time.Time
}

func (v throttleView) lockedAt(now time.Time) bool { return v.LockedUntil.After(now) }

// throttleLoad returns the effective state of key (an expired window reads as zero failures).
func (s *UserService) throttleLoad(ctx context.Context, key string, window time.Duration) throttleView {
	var row data.LoginThrottle
	if err := s.DB.WithContext(ctx).Where("throttle_key = ?", key).Limit(1).Find(&row).Error; err != nil || row.Key == "" {
		return throttleView{}
	}
	now := s.now()
	if row.LockedUntil.After(now) {
		return throttleView{Fails: row.Fails, LockedUntil: row.LockedUntil}
	}
	if !row.WindowStart.Add(window).After(now) {
		return throttleView{}
	}
	return throttleView{Fails: row.Fails}
}

// throttleHit records one failure for key. limit > 0 locks the key for lockFor once limit failures
// were seen inside window. While locked the counter is left untouched.
func (s *UserService) throttleHit(ctx context.Context, key string, limit int, window, lockFor time.Duration) throttleView {
	var out throttleView
	now := s.now().UTC()
	err := data.RetryTx(s.DB.WithContext(ctx), func(tx *gorm.DB) error {
		out = throttleView{}
		if err := tx.Clauses(clause.OnConflict{DoNothing: true}).
			Create(&data.LoginThrottle{Key: key, WindowStart: now, UpdatedAt: now}).Error; err != nil {
			return err
		}
		var row data.LoginThrottle
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("throttle_key = ?", key).Take(&row).Error; err != nil {
			return err
		}
		if row.LockedUntil.After(now) {
			out = throttleView{Fails: row.Fails, LockedUntil: row.LockedUntil}
			return nil
		}
		if !row.WindowStart.Add(window).After(now) {
			row.Fails, row.WindowStart, row.LockedUntil = 0, now, time.Time{}
		}
		row.Fails++
		if limit > 0 && row.Fails >= limit {
			row.LockedUntil = now.Add(lockFor)
		}
		row.UpdatedAt = now
		if err := tx.Model(&data.LoginThrottle{}).Where("throttle_key = ?", key).
			Updates(map[string]interface{}{
				"fails": row.Fails, "window_start": row.WindowStart,
				"locked_until": row.LockedUntil, "updated_at": row.UpdatedAt,
			}).Error; err != nil {
			return err
		}
		out = throttleView{Fails: row.Fails, LockedUntil: row.LockedUntil}
		return nil
	})
	if err != nil {
		// Fail open on a storage error: refusing every login because the counter table is
		// unavailable would be a self-inflicted outage. The error text carries no secrets.
		slog.Warn("login_throttle_unavailable", "err", err.Error())
		return throttleView{}
	}
	if rand.Intn(64) == 0 {
		s.throttleSweep(ctx)
	}
	return out
}

// throttleSweep drops counters that cannot matter any more.
func (s *UserService) throttleSweep(ctx context.Context) {
	cutoff := s.now().UTC().Add(-(s.rt().cfg.Lock + 24*time.Hour))
	_ = s.DB.WithContext(ctx).Where("updated_at < ?", cutoff).Delete(&data.LoginThrottle{}).Error
}

func (s *UserService) throttleClear(ctx context.Context, keys ...string) {
	if len(keys) == 0 {
		return
	}
	_ = s.DB.WithContext(ctx).Where("throttle_key IN ?", keys).Delete(&data.LoginThrottle{}).Error
}

// gateInfo is what loginGate learned about the request.
type gateInfo struct {
	IP string
	// UseCaptcha: this endpoint takes a captchaToken (password login). MFA verification does not.
	UseCaptcha bool
	// CaptchaPassed: a captcha was demanded and the client solved it.
	CaptchaPassed bool
	// FailMsg overrides the 401 message (log/debug only; clients branch on the code).
	FailMsg string
}

// loginGate is the pre-check shared by login and MFA verification: attempt-rate guard, lock check
// and captcha demand. It answers the request itself and returns ok=false when the caller must stop.
//
// acctKeys are the account counters to consult (each uses the per-account limit); the IP counter
// is always consulted. captchaToken is only inspected when useCaptcha is true.
func (s *UserService) loginGate(w http.ResponseWriter, r *http.Request, scope string, useCaptcha bool, captchaToken string, acctKeys ...string) (gateInfo, bool) {
	rt := s.rt()
	g := gateInfo{IP: s.clientIP(r), UseCaptcha: useCaptcha}
	if !s.guardRate(w, r, rateSubject(scope, g.IP, rt.cfg.IPRPM)) {
		return g, false
	}
	ctx := r.Context()
	now := s.now()
	views := make([]throttleView, 0, len(acctKeys)+1)
	for _, k := range acctKeys {
		views = append(views, s.throttleLoad(ctx, k, rt.cfg.Lock))
	}
	views = append(views, s.throttleLoad(ctx, ipKey(g.IP), rt.cfg.Lock))

	var until time.Time
	for _, v := range views {
		if v.lockedAt(now) && v.LockedUntil.After(until) {
			until = v.LockedUntil
		}
	}
	if !until.IsZero() {
		s.writeTooMany(w, until.Sub(now))
		return g, false
	}
	if useCaptcha && rt.cap != nil {
		need := false
		for _, v := range views {
			if v.Fails >= rt.cfg.CaptchaAfter {
				need = true
			}
		}
		if need {
			if !s.captchaOK(r, captchaToken, g.IP) {
				failData(w, bizerr.CaptchaRequired, "Captcha required", map[string]interface{}{"captchaRequired": true})
				return g, false
			}
			g.CaptchaPassed = true
		}
	}
	return g, true
}

func (s *UserService) captchaOK(r *http.Request, token, ip string) bool {
	cp := s.rt().cap
	if cp == nil {
		return true
	}
	if strings.TrimSpace(token) == "" {
		return false
	}
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	ok, err := cp.Verify(ctx, token, ip)
	if err != nil {
		return false // fail closed
	}
	return ok
}

// loginFailed records one failed credential check on the account keys and the IP, then answers the
// request: 429 when this failure locked something, 4301 when it made the captcha mandatory (and the
// client has not just solved one), otherwise the uniform 401.
func (s *UserService) loginFailed(w http.ResponseWriter, r *http.Request, g gateInfo, acctKeys ...string) {
	rt := s.rt()
	ctx := r.Context()
	now := s.now()
	var views []throttleView
	for _, k := range acctKeys {
		views = append(views, s.throttleHit(ctx, k, rt.cfg.MaxFails, rt.cfg.Lock, rt.cfg.Lock))
	}
	views = append(views, s.throttleHit(ctx, ipKey(g.IP), rt.cfg.IPMaxFails, rt.cfg.Lock, rt.cfg.Lock))
	var until time.Time
	needCaptcha := false
	for _, v := range views {
		if v.lockedAt(now) && v.LockedUntil.After(until) {
			until = v.LockedUntil
		}
		if v.Fails >= rt.cfg.CaptchaAfter {
			needCaptcha = true
		}
	}
	switch {
	case !until.IsZero():
		s.writeTooMany(w, until.Sub(now))
	case g.UseCaptcha && needCaptcha && rt.cap != nil && !g.CaptchaPassed:
		failData(w, bizerr.CaptchaRequired, "Captcha required", map[string]interface{}{"captchaRequired": true})
	default:
		msg := g.FailMsg
		if msg == "" {
			msg = "Invalid credentials"
		}
		response.WriteFail(w, 200, bizerr.Unauthorized, msg)
	}
}

func rateSubject(scope, ip string, rpm int64) ratelimit.Subject {
	return ratelimit.Subject{ID: "auth:" + scope + ":ip:" + ip, Limits: ratelimit.Limits{RPM: rpm}}
}
