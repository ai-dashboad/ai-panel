package service

import "strings"

// Notification texts (docs/SUPPORT.md 4.3). Plain text only: no markup is interpreted by the
// channels, so user-controlled values cannot inject links or formatting. Placeholders are {name}.

// Languages the UI supports; anything else falls back to English.
const (
	langEN = "en"
	langZH = "zh-CN"
	langJA = "ja"
)

type tpl struct{ Subject, Body string }

var templates = map[string]map[string]tpl{
	"topup_success": {
		langEN: {"Top-up received", "Your top-up of ${amount} has been credited. Current balance: ${balance}.\nOrder: {orderNo}"},
		langZH: {"充值到账", "您的充值 ${amount} 已到账,当前余额 ${balance}。\n订单号:{orderNo}"},
		langJA: {"チャージが完了しました", "${amount} のチャージが反映されました。現在の残高: ${balance}\n注文番号: {orderNo}"},
	},
	"balance_low": {
		langEN: {"Balance is running low", "Your balance is ${balance}. Top up so your API keys keep working: {url}"},
		langZH: {"余额不足提醒", "您的余额仅剩 ${balance},请及时充值以免 API Key 无法使用:{url}"},
		langJA: {"残高が少なくなっています", "現在の残高は ${balance} です。API キーを引き続き使うにはチャージしてください: {url}"},
	},
	"test": {
		langEN: {"Test notification", "This is a test message from AI Panel. Delivery works."},
		langZH: {"测试通知", "这是来自 AI Panel 的测试消息,投递正常。"},
		langJA: {"テスト通知", "AI Panel からのテストメッセージです。配信は正常です。"},
	},
}

// NotificationEvents lists the events a user can switch on/off, in display order.
var NotificationEvents = []string{"topup_success", "balance_low"}

func isUserEvent(e string) bool {
	for _, v := range NotificationEvents {
		if v == e {
			return true
		}
	}
	return false
}

// normalizeLang maps a user / Telegram language code onto a supported UI language.
func normalizeLang(l string) string {
	l = strings.ToLower(strings.TrimSpace(l))
	switch {
	case strings.HasPrefix(l, "zh"):
		return langZH
	case strings.HasPrefix(l, "ja"):
		return langJA
	default:
		return langEN
	}
}

// render fills the template for event/lang. ok=false when the event has no template.
func render(event, lang string, vars map[string]string) (subject, body string, ok bool) {
	byLang, found := templates[event]
	if !found {
		return "", "", false
	}
	t, found := byLang[normalizeLang(lang)]
	if !found {
		t = byLang[langEN]
	}
	pairs := make([]string, 0, len(vars)*2)
	for k, v := range vars {
		pairs = append(pairs, "{"+k+"}", v)
	}
	r := strings.NewReplacer(pairs...)
	return r.Replace(t.Subject), r.Replace(t.Body), true
}

// Telegram bot reply texts.
var botTexts = map[string]map[string]string{
	"bound": {
		langEN: "Linked. You will receive top-up and balance notifications here.\nSend /stop to pause them, /resume to turn them back on.",
		langZH: "绑定成功。充值到账和余额提醒会发到这里。\n发送 /stop 暂停通知,/resume 恢复通知。",
		langJA: "連携しました。チャージ完了や残高通知がここに届きます。\n/stop で停止、/resume で再開できます。",
	},
	"help": {
		langEN: "To link this chat, open the website → Settings → Notifications and press \"Link Telegram\".\nCommands: /stop, /resume, /help",
		langZH: "绑定本会话:请在网站「设置 → 通知」中点击「绑定 Telegram」。\n命令:/stop、/resume、/help",
		langJA: "このチャットを連携するには、サイトの「設定 → 通知」で「Telegram を連携」を押してください。\nコマンド: /stop /resume /help",
	},
	"badcode": {
		langEN: "This link code is invalid or expired. Please start again from the website.",
		langZH: "绑定码无效或已过期,请回到网站重新发起。",
		langJA: "コードが無効か期限切れです。サイトからやり直してください。",
	},
	"taken": {
		langEN: "This Telegram account is already linked to another user. Unlink it there first.",
		langZH: "该 Telegram 账号已绑定到另一个用户,请先在对方账户中解绑。",
		langJA: "この Telegram は別のユーザーに連携済みです。先にそちらで解除してください。",
	},
	"stopped": {
		langEN: "Notifications paused. Send /resume to turn them back on.",
		langZH: "已暂停通知。发送 /resume 可恢复。",
		langJA: "通知を停止しました。/resume で再開できます。",
	},
	"resumed": {
		langEN: "Notifications resumed.",
		langZH: "已恢复通知。",
		langJA: "通知を再開しました。",
	},
	"notlinked": {
		langEN: "This chat is not linked to an account yet. Send /help.",
		langZH: "此会话尚未绑定账号,发送 /help 查看方法。",
		langJA: "このチャットはまだアカウントに連携されていません。/help を送信してください。",
	},
}

func botText(key, lang string) string {
	m := botTexts[key]
	if t, ok := m[normalizeLang(lang)]; ok {
		return t
	}
	return m[langEN]
}
