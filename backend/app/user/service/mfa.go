package service

import (
	"context"
	"net/http"
	"strings"

	"github.com/ai-dashboad/ai-panel/backend/internal/data"
	bizerr "github.com/ai-dashboad/ai-panel/backend/pkg/errors"
	mw "github.com/ai-dashboad/ai-panel/backend/pkg/middleware"
	"github.com/ai-dashboad/ai-panel/backend/pkg/response"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

// ---- second factor at sign-in: POST /api/v1/auth/mfa/verify ----

type mfaVerifyReq struct {
	MFAToken     string `json:"mfaToken"`
	Code         string `json:"code"`
	RecoveryCode string `json:"recoveryCode"`
}

// mfaVerify turns an mfaToken + TOTP/recovery code into a session. Wrong codes count toward the
// same throttle as passwords (account + IP) and lock the same way.
func (s *UserService) mfaVerify(w http.ResponseWriter, r *http.Request) {
	var req mfaVerifyReq
	if !readJSON(w, r, &req) {
		return
	}
	claims, err := s.JWT.ParseScoped(req.MFAToken, mfaPurpose)
	if err != nil {
		if s.guardRate(w, r, rateSubject("mfa", s.clientIP(r), s.rt().cfg.IPRPM)) {
			response.WriteFail(w, 200, bizerr.Unauthorized, "Invalid or expired mfaToken")
		}
		return
	}
	var u data.User
	if err := s.DB.Take(&u, claims.UserID).Error; err != nil || u.ID == 0 {
		response.WriteFail(w, 200, bizerr.Unauthorized, "Invalid or expired mfaToken")
		return
	}
	// Same account counter as password login by user name (shared lock), plus the IP counter.
	ak := acctKey(u.Username)
	g, ok := s.loginGate(w, r, "mfa", false, "", ak)
	if !ok {
		return
	}
	g.FailMsg = "Invalid code"
	if u.Status != 1 {
		response.WriteFail(w, 200, bizerr.Forbidden, "Account is disabled")
		return
	}
	code, rec := strings.TrimSpace(req.Code), strings.TrimSpace(req.RecoveryCode)
	if code == "" && rec == "" {
		response.WriteFail(w, 200, bizerr.ParamError, "code or recoveryCode required")
		return
	}
	var good bool
	if code != "" {
		good = s.consumeTOTP(r.Context(), u.ID, code)
	} else {
		good = s.consumeRecoveryCode(r.Context(), u.ID, rec)
	}
	if !good {
		s.recordLogin(r, u, "mfa", false)
		s.loginFailed(w, r, g, ak)
		return
	}
	s.throttleClear(r.Context(), ak, acctKey(u.Email))
	s.finishLogin(w, r, u, "mfa")
}

// consumeTOTP verifies code against the user's enabled TOTP and burns the time step so the same
// code cannot be replayed.
func (s *UserService) consumeTOTP(ctx context.Context, uid int64, code string) bool {
	var row data.UserTOTP
	if err := s.DB.WithContext(ctx).Where("user_id = ? AND enabled = ?", uid, true).Limit(1).Find(&row).Error; err != nil || row.ID == 0 {
		return false
	}
	return s.matchAndBurn(ctx, row, code)
}

func (s *UserService) matchAndBurn(ctx context.Context, row data.UserTOTP, code string) bool {
	secret, err := s.openTOTPSecret(row.Secret)
	if err != nil {
		return false
	}
	step, ok := totpMatch(secret, code, s.now(), row.LastStep)
	if !ok {
		return false
	}
	res := s.DB.WithContext(ctx).Model(&data.UserTOTP{}).
		Where("id = ? AND last_step < ?", row.ID, step).Update("last_step", step)
	return res.Error == nil && res.RowsAffected == 1
}

// consumeRecoveryCode marks a matching unused recovery code as used (single use, atomic).
func (s *UserService) consumeRecoveryCode(ctx context.Context, uid int64, code string) bool {
	if len(normalizeRecoveryCode(code)) != 16 {
		return false
	}
	now := s.now().UTC()
	res := s.DB.WithContext(ctx).Model(&data.RecoveryCode{}).
		Where("user_id = ? AND code_hash = ? AND used_at IS NULL", uid, hashRecoveryCode(code)).
		Update("used_at", now)
	return res.Error == nil && res.RowsAffected == 1
}

func (s *UserService) openTOTPSecret(stored string) ([]byte, error) {
	plain, err := totpBox.Decrypt(stored)
	if err != nil {
		return nil, err
	}
	return b32.DecodeString(strings.ToUpper(plain))
}

// ---- hooks used by the alternative login methods (alt_routes.go: altMFA / altReauth) ----

// oauthMFAChallenge: when the account has TOTP, return the 5-minute mfaToken (same token that
// POST /auth/mfa/verify accepts) so OAuth sign-in honours the second factor.
func (s *UserService) oauthMFAChallenge(uid int64) (string, bool, error) {
	if !s.totpEnabled(uid) {
		return "", false, nil
	}
	var u data.User
	if err := s.DB.Take(&u, uid).Error; err != nil {
		return "", false, err
	}
	tok, _, err := s.JWT.IssueScoped(u.ID, u.Username, mfaPurpose, mfaTokenTTL)
	return tok, true, err
}

// verifyReauthTOTP re-authenticates a password-less account with TOTP / a recovery code. Failures
// count on the re-authentication counter (and lock it like a password would).
func (s *UserService) verifyReauthTOTP(uid int64, code string) (enabled, ok bool) {
	if !s.totpEnabled(uid) {
		return false, false
	}
	ctx := context.Background()
	rt := s.rt()
	if v := s.throttleLoad(ctx, reauthKey(uid), rt.cfg.Lock); v.lockedAt(s.now()) {
		return true, false
	}
	if s.consumeTOTP(ctx, uid, code) || s.consumeRecoveryCode(ctx, uid, code) {
		s.throttleClear(ctx, reauthKey(uid))
		return true, true
	}
	s.throttleHit(ctx, reauthKey(uid), rt.cfg.MaxFails, rt.cfg.Lock, rt.cfg.Lock)
	return true, false
}

// ---- TOTP management (authenticated): /api/v1/users/me/2fa/... ----

// reauthUser loads the caller and applies the shared re-authentication lock + IP rate guard.
// It answers the request itself and returns ok=false when the caller must stop.
func (s *UserService) reauthUser(w http.ResponseWriter, r *http.Request) (data.User, bool) {
	uid, ok := mw.RequireUser(w, r)
	if !ok {
		return data.User{}, false
	}
	if !s.guardRate(w, r, rateSubject("reauth", s.clientIP(r), s.rt().cfg.IPRPM)) {
		return data.User{}, false
	}
	var u data.User
	if err := s.DB.Take(&u, uid).Error; err != nil || u.ID == 0 {
		response.WriteFail(w, 200, bizerr.NotFound, "User not found")
		return data.User{}, false
	}
	now := s.now()
	if v := s.throttleLoad(r.Context(), reauthKey(uid), s.rt().cfg.Lock); v.lockedAt(now) {
		s.writeTooMany(w, v.LockedUntil.Sub(now))
		return data.User{}, false
	}
	return u, true
}

// reauthFailed counts a failed re-authentication and answers 401 (or 429 when it locked).
func (s *UserService) reauthFailed(w http.ResponseWriter, r *http.Request, uid int64, msg string) {
	rt := s.rt()
	v := s.throttleHit(r.Context(), reauthKey(uid), rt.cfg.MaxFails, rt.cfg.Lock, rt.cfg.Lock)
	if now := s.now(); v.lockedAt(now) {
		s.writeTooMany(w, v.LockedUntil.Sub(now))
		return
	}
	response.WriteFail(w, 200, bizerr.Unauthorized, msg)
}

// checkPassword verifies the current password when the account has one. Accounts without a
// password (OAuth/passkey only) are already authenticated by their session.
func (s *UserService) checkPassword(w http.ResponseWriter, r *http.Request, u data.User, password string) bool {
	if !hasUsablePassword(u.PasswordHash) {
		return true
	}
	if bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(password)) != nil {
		s.reauthFailed(w, r, u.ID, "Invalid password")
		return false
	}
	return true
}

type totpSetupReq struct {
	Password string `json:"password"`
}

// totpSetup starts enrolment: stores a PENDING secret (sealed) and returns it for the authenticator app.
func (s *UserService) totpSetup(w http.ResponseWriter, r *http.Request) {
	var req totpSetupReq
	if !readJSON(w, r, &req) {
		return
	}
	u, ok := s.reauthUser(w, r)
	if !ok {
		return
	}
	if s.totpEnabled(u.ID) {
		response.WriteFail(w, 200, bizerr.Conflict, "Two-factor authentication is already enabled")
		return
	}
	if !s.checkPassword(w, r, u, req.Password) {
		return
	}
	_, text, err := newTOTPSecret()
	if err != nil {
		response.WriteFail(w, 200, bizerr.InternalError, "Could not generate secret")
		return
	}
	sealed, err := totpBox.Encrypt(text)
	if err != nil {
		response.WriteFail(w, 200, bizerr.InternalError, "Could not protect secret")
		return
	}
	err = data.RetryTx(s.DB.WithContext(r.Context()), func(tx *gorm.DB) error {
		if err := tx.Where("user_id = ? AND enabled = ?", u.ID, false).Delete(&data.UserTOTP{}).Error; err != nil {
			return err
		}
		return tx.Create(&data.UserTOTP{UserID: u.ID, Secret: sealed, Enabled: false, CreatedAt: s.now().UTC()}).Error
	})
	if err != nil {
		response.WriteFail(w, 200, bizerr.Conflict, "Setup already in progress, retry")
		return
	}
	response.WriteOK(w, map[string]interface{}{"secret": text, "otpauthUrl": otpauthURL(u.Username, text)})
}

type totpCodeReq struct {
	Code     string `json:"code"`
	Password string `json:"password"`
}

// totpEnable confirms the pending secret with a first code, switches TOTP on and returns the
// recovery codes (shown once; only hashes are stored).
func (s *UserService) totpEnable(w http.ResponseWriter, r *http.Request) {
	var req totpCodeReq
	if !readJSON(w, r, &req) {
		return
	}
	u, ok := s.reauthUser(w, r)
	if !ok {
		return
	}
	var row data.UserTOTP
	if err := s.DB.WithContext(r.Context()).Where("user_id = ?", u.ID).Limit(1).Find(&row).Error; err != nil || row.ID == 0 {
		response.WriteFail(w, 200, bizerr.ParamError, "Start setup first")
		return
	}
	if row.Enabled {
		response.WriteFail(w, 200, bizerr.Conflict, "Two-factor authentication is already enabled")
		return
	}
	secret, err := s.openTOTPSecret(row.Secret)
	if err != nil {
		response.WriteFail(w, 200, bizerr.InternalError, "Stored secret unreadable")
		return
	}
	step, good := totpMatch(secret, req.Code, s.now(), 0)
	if !good {
		s.reauthFailed(w, r, u.ID, "Invalid code")
		return
	}
	codes, err := s.replaceRecoveryCodes(r.Context(), u.ID, func(tx *gorm.DB) error {
		now := s.now().UTC()
		res := tx.Model(&data.UserTOTP{}).Where("id = ? AND enabled = ?", row.ID, false).
			Updates(map[string]interface{}{"enabled": true, "enabled_at": now, "last_step": step})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected != 1 {
			return gorm.ErrRecordNotFound
		}
		return nil
	})
	if err != nil {
		response.WriteFail(w, 200, bizerr.Conflict, "Could not enable, retry setup")
		return
	}
	s.throttleClear(r.Context(), reauthKey(u.ID))
	response.WriteOK(w, map[string]interface{}{"recoveryCodes": codes})
}

// replaceRecoveryCodes runs pre (optional) and swaps the user's recovery codes for 10 new ones in
// one transaction. It returns the plaintext codes (the only time they exist).
func (s *UserService) replaceRecoveryCodes(ctx context.Context, uid int64, pre func(tx *gorm.DB) error) ([]string, error) {
	var codes []string
	err := data.RetryTx(s.DB.WithContext(ctx), func(tx *gorm.DB) error {
		codes = codes[:0]
		if pre != nil {
			if err := pre(tx); err != nil {
				return err
			}
		}
		if err := tx.Where("user_id = ?", uid).Delete(&data.RecoveryCode{}).Error; err != nil {
			return err
		}
		now := s.now().UTC()
		rows := make([]data.RecoveryCode, 0, recoveryCodeCount)
		for i := 0; i < recoveryCodeCount; i++ {
			c, err := newRecoveryCode()
			if err != nil {
				return err
			}
			codes = append(codes, c)
			rows = append(rows, data.RecoveryCode{UserID: uid, CodeHash: hashRecoveryCode(c), CreatedAt: now})
		}
		return tx.Create(&rows).Error
	})
	if err != nil {
		return nil, err
	}
	return codes, nil
}

// secondFactor checks a TOTP code or an unused recovery code (both are consumed on success).
func (s *UserService) secondFactor(ctx context.Context, uid int64, code string) bool {
	code = strings.TrimSpace(code)
	if code == "" {
		return false
	}
	if s.consumeTOTP(ctx, uid, code) {
		return true
	}
	return s.consumeRecoveryCode(ctx, uid, code)
}

// totpDisable turns TOTP off (password + current code or recovery code required).
func (s *UserService) totpDisable(w http.ResponseWriter, r *http.Request) {
	var req totpCodeReq
	if !readJSON(w, r, &req) {
		return
	}
	u, ok := s.reauthUser(w, r)
	if !ok {
		return
	}
	if !s.totpEnabled(u.ID) {
		response.WriteFail(w, 200, bizerr.ParamError, "Two-factor authentication is not enabled")
		return
	}
	if !s.checkPassword(w, r, u, req.Password) {
		return
	}
	if !s.secondFactor(r.Context(), u.ID, req.Code) {
		s.reauthFailed(w, r, u.ID, "Invalid code")
		return
	}
	err := data.RetryTx(s.DB.WithContext(r.Context()), func(tx *gorm.DB) error {
		if err := tx.Where("user_id = ?", u.ID).Delete(&data.UserTOTP{}).Error; err != nil {
			return err
		}
		if err := tx.Where("user_id = ?", u.ID).Delete(&data.RecoveryCode{}).Error; err != nil {
			return err
		}
		return data.BumpTokenVersion(tx, u.ID)
	})
	if err != nil {
		response.WriteFail(w, 200, bizerr.InternalError, "Could not disable")
		return
	}
	s.throttleClear(r.Context(), reauthKey(u.ID))
	// Re-load so loginResult signs with the bumped TokenVersion; other sessions die, this one stays.
	if err := s.DB.Take(&u, u.ID).Error; err != nil {
		response.WriteFail(w, 200, bizerr.InternalError, "Could not disable")
		return
	}
	res, err := s.loginResult(u)
	if err != nil {
		response.WriteFail(w, 200, bizerr.InternalError, err.Error())
		return
	}
	res["ok"] = true
	response.WriteOK(w, res)
}

// recoveryRegenerate replaces all recovery codes (password + current code required).
func (s *UserService) recoveryRegenerate(w http.ResponseWriter, r *http.Request) {
	var req totpCodeReq
	if !readJSON(w, r, &req) {
		return
	}
	u, ok := s.reauthUser(w, r)
	if !ok {
		return
	}
	if !s.totpEnabled(u.ID) {
		response.WriteFail(w, 200, bizerr.ParamError, "Two-factor authentication is not enabled")
		return
	}
	if !s.checkPassword(w, r, u, req.Password) {
		return
	}
	// a recovery code is accepted here too, but burns itself and is then replaced with the rest
	if !s.secondFactor(r.Context(), u.ID, req.Code) {
		s.reauthFailed(w, r, u.ID, "Invalid code")
		return
	}
	codes, err := s.replaceRecoveryCodes(r.Context(), u.ID, nil)
	if err != nil {
		response.WriteFail(w, 200, bizerr.InternalError, "Could not regenerate")
		return
	}
	s.throttleClear(r.Context(), reauthKey(u.ID))
	response.WriteOK(w, map[string]interface{}{"recoveryCodes": codes})
}
