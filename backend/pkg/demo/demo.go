// Package demo holds the public-demo switches: AI_PANEL_MODE=demo turns the
// instance into a read-only, auto-resetting showcase. Unset (default) is
// production behaviour and none of this package's guards are installed.
package demo

import (
	"os"
	"strconv"
	"strings"
	"time"
)

const (
	// DefaultDocsURL is shown in the read-only error and the UI banner.
	DefaultDocsURL = "https://docs.ai.dtok.io"
	// DefaultGithubURL is exposed via GET /api/v1/system/mode.
	DefaultGithubURL = "https://github.com/ai-dashboad/ai-panel"
	// DefaultResetHours is the interval between full re-seeds.
	DefaultResetHours = 6.0

	// Username / Password of the public one-click demo account (role admin).
	Username = "demo"
	Password = "demo123"
)

// Enabled reports AI_PANEL_MODE=demo.
func Enabled() bool {
	return strings.EqualFold(strings.TrimSpace(os.Getenv("AI_PANEL_MODE")), "demo")
}

// Mode returns "demo" or "production".
func Mode() string {
	if Enabled() {
		return "demo"
	}
	return "production"
}

// DocsURL returns AI_PANEL_DOCS_URL or the default.
func DocsURL() string {
	if v := strings.TrimSpace(os.Getenv("AI_PANEL_DOCS_URL")); v != "" {
		return v
	}
	return DefaultDocsURL
}

// GithubURL returns AI_PANEL_GITHUB_URL or the default.
func GithubURL() string {
	if v := strings.TrimSpace(os.Getenv("AI_PANEL_GITHUB_URL")); v != "" {
		return v
	}
	return DefaultGithubURL
}

// ResetInterval returns AI_PANEL_DEMO_RESET_HOURS as a duration (default 6h).
// A value <= 0 disables the periodic reset (startup reseed still happens).
func ResetInterval() time.Duration {
	v := strings.TrimSpace(os.Getenv("AI_PANEL_DEMO_RESET_HOURS"))
	if v == "" {
		return time.Duration(DefaultResetHours * float64(time.Hour))
	}
	h, err := strconv.ParseFloat(v, 64)
	if err != nil {
		return time.Duration(DefaultResetHours * float64(time.Hour))
	}
	if h <= 0 {
		return 0
	}
	return time.Duration(h * float64(time.Hour))
}
