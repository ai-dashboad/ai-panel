package service

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"log/slog"
	"net/http"
	"net/mail"
	"net/url"
	"strings"
	"time"

	"github.com/ai-dashboad/ai-panel/backend/internal/data"
	bizerr "github.com/ai-dashboad/ai-panel/backend/pkg/errors"
	"github.com/ai-dashboad/ai-panel/backend/pkg/mailer"
	"github.com/ai-dashboad/ai-panel/backend/pkg/ratelimit"
	"github.com/ai-dashboad/ai-panel/backend/pkg/response"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

// passwordResetAvailable: mail is configured AND there is a trusted public URL to put in the link.
// (Links are never built from the Host header: that would allow reset-link poisoning.)
func (s *UserService) passwordResetAvailable() bool {
	return s.rt().mail != nil && s.publicURL() != ""
}

type forgotReq struct {
	Email        string `json:"email"`
	CaptchaToken string `json:"captchaToken"`
}

// forgotPassword: POST /api/v1/auth/password/forgot. Always answers {ok:true} for a well-formed
// request (no account enumeration) and does identical work on the request path whether or not the
// account exists; the lookup and the mail happen in the background.
func (s *UserService) forgotPassword(w http.ResponseWriter, r *http.Request) {
	var req forgotReq
	if !readJSON(w, r, &req) {
		return
	}
	if !s.passwordResetAvailable() {
		response.WriteFail(w, 200, bizerr.ServiceUnavailable, "Password reset is not available")
		return
	}
	email := strings.ToLower(strings.TrimSpace(req.Email))
	if _, err := mail.ParseAddress(email); err != nil || len(email) > 254 || strings.ContainsAny(email, "\r\n") {
		response.WriteFail(w, 200, bizerr.ParamError, "Invalid email")
		return
	}
	rt := s.rt()
	ip := s.clientIP(r)
	eh := sha256Hex(email)
	// hard limits (shared Redis limiter): per IP and per target mailbox
	if !s.guardRate(w, r,
		ratelimit.Subject{ID: "auth:forgot:ip:" + ip, Limits: ratelimit.Limits{RPM: 10}},
		ratelimit.Subject{ID: "auth:forgot:mail:" + eh, Limits: ratelimit.Limits{RPM: 3}},
	) {
		return
	}
	// soft limit: after CaptchaAfter requests per hour from this IP or for this address, demand a captcha
	ctx := r.Context()
	if rt.cap != nil {
		ipv := s.throttleLoad(ctx, keyForgotIP+clipStr(ip, 64), forgotWindow)
		mv := s.throttleLoad(ctx, keyForgotMail+eh, forgotWindow)
		if ipv.Fails >= rt.cfg.CaptchaAfter || mv.Fails >= rt.cfg.CaptchaAfter {
			if !s.captchaOK(r, req.CaptchaToken, ip) {
				failData(w, bizerr.CaptchaRequired, "Captcha required", map[string]interface{}{"captchaRequired": true})
				return
			}
		}
	}
	s.throttleHit(ctx, keyForgotIP+clipStr(ip, 64), 0, forgotWindow, 0)
	s.throttleHit(ctx, keyForgotMail+eh, 0, forgotWindow, 0)

	s.runAsync(func() { s.issueResetMail(email, ip) })
	response.WriteOK(w, map[string]bool{"ok": true})
}

// issueResetMail creates the token and sends the link when an account owns this address.
func (s *UserService) issueResetMail(email, ip string) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	var us []data.User
	if err := s.DB.WithContext(ctx).Where("LOWER(email) = ?", email).Limit(2).Find(&us).Error; err != nil || len(us) != 1 {
		return // unknown or ambiguous address: silently nothing
	}
	u := us[0]
	now := s.now().UTC()
	var recent int64
	_ = s.DB.WithContext(ctx).Model(&data.PasswordResetToken{}).
		Where("user_id = ? AND created_at > ?", u.ID, now.Add(-time.Hour)).Count(&recent).Error
	if recent >= resetMaxPerHour {
		return
	}
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return
	}
	token := base64.RawURLEncoding.EncodeToString(raw)
	row := data.PasswordResetToken{
		UserID: u.ID, TokenHash: sha256Hex(token), CreatedAt: now,
		ExpiresAt: now.Add(resetTokenTTL), IP: clipStr(ip, 64),
	}
	if err := s.DB.WithContext(ctx).Create(&row).Error; err != nil {
		slog.Warn("password_reset_token_failed", "err", err.Error())
		return
	}
	link := s.publicURL() + "/reset-password?token=" + url.QueryEscape(token)
	s.sendMailNow(ctx, resetMail(u, link))
}

// sendMailNow sends synchronously (already off the request path).
func (s *UserService) sendMailNow(ctx context.Context, m mailer.Message) {
	snd := s.rt().mail
	if snd == nil {
		return
	}
	if err := snd.Send(ctx, m); err != nil {
		slog.Warn("auth_mail_failed", "err", err.Error())
	}
}

type resetReq struct {
	Token       string `json:"token"`
	NewPassword string `json:"newPassword"`
}

// resetPassword: POST /api/v1/auth/password/reset. The token is single use and valid for 30
// minutes. Bumps token_version so previously issued session JWTs stop working immediately.
func (s *UserService) resetPassword(w http.ResponseWriter, r *http.Request) {
	var req resetReq
	if !readJSON(w, r, &req) {
		return
	}
	if !s.guardRate(w, r, rateSubject("reset", s.clientIP(r), s.rt().cfg.IPRPM)) {
		return
	}
	token := strings.TrimSpace(req.Token)
	if token == "" || len(token) > 256 {
		response.WriteFail(w, 200, bizerr.ParamError, "Invalid or expired token")
		return
	}
	if len(req.NewPassword) < minPasswordLen || len(req.NewPassword) > maxPasswordBytes {
		response.WriteFail(w, 200, bizerr.ParamError, "Password must be 6-72 bytes")
		return
	}
	ctx := r.Context()
	now := s.now().UTC()
	th := sha256Hex(token)

	// cheap pre-check so unknown/expired tokens do not cost a bcrypt hash
	var pre data.PasswordResetToken
	if err := s.DB.WithContext(ctx).Where("token_hash = ?", th).Limit(1).Find(&pre).Error; err != nil || pre.ID == 0 ||
		pre.UsedAt != nil || !pre.ExpiresAt.After(now) {
		response.WriteFail(w, 200, bizerr.ParamError, "Invalid or expired token")
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(req.NewPassword), bcrypt.DefaultCost)
	if err != nil {
		response.WriteFail(w, 200, bizerr.InternalError, "Could not hash password")
		return
	}

	var u data.User
	used := false
	err = data.RetryTx(s.DB.WithContext(ctx), func(tx *gorm.DB) error {
		used = false
		// claim the token atomically: only one concurrent request can flip used_at
		res := tx.Model(&data.PasswordResetToken{}).
			Where("token_hash = ? AND used_at IS NULL AND expires_at > ?", th, now).
			Update("used_at", now)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected != 1 {
			return nil
		}
		used = true
		if err := tx.Take(&u, pre.UserID).Error; err != nil {
			return err
		}
		if err := tx.Model(&data.User{}).Where("id = ?", u.ID).
			Updates(map[string]interface{}{"password_hash": string(hash), "must_change_password": false, "updated_at": now}).Error; err != nil {
			return err
		}
		if err := data.BumpTokenVersion(tx, u.ID); err != nil {
			return err
		}
		// every other outstanding link of this account dies with the password change
		return tx.Model(&data.PasswordResetToken{}).Where("user_id = ? AND used_at IS NULL", u.ID).
			Update("used_at", now).Error
	})
	if err != nil {
		response.WriteFail(w, 200, bizerr.InternalError, "Could not reset password")
		return
	}
	if !used {
		response.WriteFail(w, 200, bizerr.ParamError, "Invalid or expired token")
		return
	}
	// the account owner proved control of the mailbox: lift failure locks on this account
	s.throttleClear(ctx, acctKey(u.Username), acctKey(u.Email), reauthKey(u.ID))
	if u.Email != "" {
		s.sendMail(passwordChangedMail(u, s.publicURL()))
	}
	response.WriteOK(w, map[string]bool{"ok": true})
}

func resetMail(u data.User, link string) mailer.Message {
	if isChinese(u.Language) {
		return mailer.Message{To: u.Email, Subject: "AI Panel：重置密码", Body: "你好 " + u.Username + "，\n\n" +
			"我们收到了重置你 AI Panel 账号密码的请求。点击下面的链接设置新密码（30 分钟内有效，只能使用一次）：\n\n" + link + "\n\n" +
			"如果这不是你本人的操作，请忽略这封邮件，你的密码不会改变。\n"}
	}
	return mailer.Message{To: u.Email, Subject: "AI Panel: reset your password", Body: "Hi " + u.Username + ",\n\n" +
		"We received a request to reset the password of your AI Panel account. Use this link to choose a new one " +
		"(valid for 30 minutes, single use):\n\n" + link + "\n\n" +
		"If you did not ask for this, ignore this e-mail; your password stays unchanged.\n"}
}

func passwordChangedMail(u data.User, publicURL string) mailer.Message {
	tail := ""
	if publicURL != "" {
		tail = "\n" + publicURL + "\n"
	}
	if isChinese(u.Language) {
		return mailer.Message{To: u.Email, Subject: "AI Panel：密码已修改", Body: "你好 " + u.Username + "，\n\n你的 AI Panel 密码刚刚通过“忘记密码”被重置。" +
			"如果这不是你本人的操作，请立即联系管理员并检查两步验证。\n" + tail}
	}
	return mailer.Message{To: u.Email, Subject: "AI Panel: your password was changed", Body: "Hi " + u.Username + ",\n\n" +
		"Your AI Panel password was just reset with \"Forgot password\". If this was not you, contact your administrator " +
		"and review your two-factor settings right away.\n" + tail}
}
