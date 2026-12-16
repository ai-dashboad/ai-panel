package service

import (
	"fmt"
	"log/slog"
	"math/rand"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/ai-dashboad/ai-panel/backend/internal/data"
	"github.com/ai-dashboad/ai-panel/backend/pkg/demo"
	bizerr "github.com/ai-dashboad/ai-panel/backend/pkg/errors"
	"github.com/ai-dashboad/ai-panel/backend/pkg/mailer"
	"github.com/ai-dashboad/ai-panel/backend/pkg/response"
)

// loginResult is the success payload shared by every login method (password, MFA verify, passkey,
// QR approve, OAuth). Shape: {token, expiresAt, user}.
func (s *UserService) loginResult(u data.User) (map[string]interface{}, error) {
	if u.Role == "" {
		u.Role = "employee"
	}
	token, exp, err := s.JWT.IssueVersion(u.ID, u.Username, u.Role, u.TokenVersion)
	if err != nil {
		return nil, err
	}
	return map[string]interface{}{
		"token":     token,
		"expiresAt": exp.UTC().Format(time.RFC3339),
		"user":      userDTO(u),
	}, nil
}

// finishLogin is the single place where an authenticated user becomes a session. Every login
// method MUST end here so cross-cutting behaviour (disabled accounts, login events, new-device
// alerts) is applied once. method is one of: password | mfa | passkey | qr | oauth:<provider>.
func (s *UserService) finishLogin(w http.ResponseWriter, r *http.Request, u data.User, method string) {
	if u.Status != 1 {
		response.WriteFail(w, 200, bizerr.Forbidden, "Account is disabled")
		return
	}
	res, err := s.loginResult(u)
	if err != nil {
		response.WriteFail(w, 200, bizerr.InternalError, err.Error())
		return
	}
	s.recordLogin(r, u, method, true) // never blocks or fails the login
	response.WriteOK(w, res)
}

// ---- login events and the new-device alert ----

// recordLogin stores a login event and, for a successful sign-in from a device (UA family + IP
// network) the user never used before, sends the "new sign-in" e-mail. The very first sign-in of an
// account (no history, e.g. right after registration or this feature's upgrade) is not alerted.
// Errors are logged and swallowed.
func (s *UserService) recordLogin(r *http.Request, u data.User, method string, success bool) {
	if demo.Enabled() {
		return // the shared read-only demo account: no history to keep, no mail to send
	}
	ip := s.clientIP(r)
	ua := data.ClipString(r.UserAgent(), 255)
	family := uaFamily(r.UserAgent())
	key := sha256Hex(family + "|" + ipNetwork(ip))
	now := s.now().UTC()

	newDevice := false
	hadHistory := false
	if success {
		var seen, prior int64
		if err := s.DB.Model(&data.LoginEvent{}).Where("user_id = ? AND success = ?", u.ID, true).Count(&prior).Error; err == nil {
			hadHistory = prior > 0
		}
		if err := s.DB.Model(&data.LoginEvent{}).Where("user_id = ? AND success = ? AND device_key = ?", u.ID, true, key).Count(&seen).Error; err == nil {
			newDevice = seen == 0
		}
	}
	ev := data.LoginEvent{
		UserID: u.ID, CreatedAt: now, Method: data.ClipString(method, 48), Success: success,
		IP: ip, UserAgent: ua, DeviceKey: key, NewDevice: newDevice,
	}
	if err := s.DB.Create(&ev).Error; err != nil {
		slog.Warn("login_event_failed", "err", err.Error())
		return
	}
	if rand.Intn(16) == 0 { // keep the table bounded: 180 days of history
		_ = s.DB.Where("user_id = ? AND created_at < ?", u.ID, now.Add(-180*24*time.Hour)).Delete(&data.LoginEvent{}).Error
	}
	if success && newDevice && hadHistory && s.rt().mail != nil && u.Email != "" {
		s.sendMail(newLoginMail(u, method, ip, family, now, s.publicURL()))
	}
}

// uaFamily reduces a User-Agent to "<browser> on <os>" (no versions: a browser update must not
// look like a new device).
func uaFamily(ua string) string {
	l := strings.ToLower(ua)
	browser := "Other"
	switch {
	case l == "":
		return "Unknown"
	case strings.Contains(l, "edg/") || strings.Contains(l, "edge/"):
		browser = "Edge"
	case strings.Contains(l, "opr/") || strings.Contains(l, "opera"):
		browser = "Opera"
	case strings.Contains(l, "firefox/") || strings.Contains(l, "fxios/"):
		browser = "Firefox"
	case strings.Contains(l, "chrome/") || strings.Contains(l, "crios/"):
		browser = "Chrome"
	case strings.Contains(l, "safari/"):
		browser = "Safari"
	case strings.HasPrefix(l, "curl/"):
		browser = "curl"
	}
	os := "Other"
	switch {
	case strings.Contains(l, "iphone") || strings.Contains(l, "ipad") || strings.Contains(l, "ios"):
		os = "iOS"
	case strings.Contains(l, "android"):
		os = "Android"
	case strings.Contains(l, "windows"):
		os = "Windows"
	case strings.Contains(l, "mac os x") || strings.Contains(l, "macintosh"):
		os = "macOS"
	case strings.Contains(l, "cros"):
		os = "ChromeOS"
	case strings.Contains(l, "linux"):
		os = "Linux"
	}
	return browser + " on " + os
}

// ipNetwork collapses an address to its /24 (IPv4) or /64 (IPv6) network.
func ipNetwork(ip string) string {
	p := net.ParseIP(ip)
	if p == nil {
		return ip
	}
	if v4 := p.To4(); v4 != nil {
		return v4.Mask(net.CIDRMask(24, 32)).String() + "/24"
	}
	return p.Mask(net.CIDRMask(64, 128)).String() + "/64"
}

func isChinese(lang string) bool { return strings.HasPrefix(strings.ToLower(lang), "zh") }

func methodLabel(method string, zh bool) string {
	m := strings.ToLower(method)
	switch {
	case m == "password":
		if zh {
			return "密码"
		}
		return "password"
	case m == "mfa":
		if zh {
			return "密码 + 两步验证"
		}
		return "password + two-factor"
	case m == "passkey":
		if zh {
			return "通行密钥"
		}
		return "passkey"
	case m == "qr":
		if zh {
			return "扫码"
		}
		return "QR code"
	case strings.HasPrefix(m, "oauth:"):
		return strings.TrimPrefix(method, "oauth:")
	}
	return method
}

func newLoginMail(u data.User, method, ip, family string, at time.Time, publicURL string) mailer.Message {
	zh := isChinese(u.Language)
	when := at.UTC().Format("2006-01-02 15:04:05 UTC")
	if zh {
		body := fmt.Sprintf("你好 %s，\n\n你的 AI Panel 账号刚刚在一台新设备上登录：\n\n  时间：%s\n  设备：%s\n  IP：%s\n  方式：%s\n\n"+
			"如果这是你本人的操作，无需处理。\n如果不是，请立即修改密码，并在“安全设置”中检查登录记录与两步验证。\n",
			u.Username, when, family, ip, methodLabel(method, true))
		if publicURL != "" {
			body += "\n" + publicURL + "\n"
		}
		return mailer.Message{To: u.Email, Subject: "AI Panel：新设备登录提醒", Body: body}
	}
	body := fmt.Sprintf("Hi %s,\n\nYour AI Panel account was just signed in from a new device:\n\n  Time:   %s\n  Device: %s\n  IP:     %s\n  Method: %s\n\n"+
		"If this was you, no action is needed.\nIf not, change your password right away and review your sign-in history and two-factor settings.\n",
		u.Username, when, family, ip, methodLabel(method, false))
	if publicURL != "" {
		body += "\n" + publicURL + "\n"
	}
	return mailer.Message{To: u.Email, Subject: "AI Panel: new sign-in to your account", Body: body}
}
