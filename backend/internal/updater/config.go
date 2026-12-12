// Package updater implements the AI Panel upgrade supervisor used by Docker installs.
//
// It replaces Watchtower: it pulls a new gateway image, switches the gateway container with
// `docker compose up`, gates the switch on health checks and rolls back automatically when the
// new version does not come up. Standard library only; all docker interaction goes through the
// docker CLI with argument arrays (never a shell).
package updater

import (
	"errors"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Version is injected at link time (-X main.version=...).
var Version = "dev"

// Config is the runtime configuration, read from the environment (see FromEnv).
type Config struct {
	Listen      string // HTTP listen address (internal network only)
	Token       string // Bearer token required on every /v1 call
	ProjectDir  string // install dir, mounted at the same absolute path as on the host
	StatePath   string // persisted status file
	Service     string // compose service name of the gateway
	Container   string // gateway container name
	GatewayURL  string // base URL of the gateway on the shared network
	Policy      string // "auto" | "off": periodic automatic upgrades
	Interval    time.Duration
	Backup      bool
	BackupKeep  int
	Health      time.Duration // health gate timeout
	Stable      time.Duration // post-healthy observation window
	StopTimeout time.Duration // graceful stop (SSE drain) used for the backup stop
	KeepTags    int           // rollback tags to keep
}

var tagRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`)
var nameRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,63}$`)

// ValidTag reports whether s is an acceptable image tag (letters, digits, '.', '_', '-'; must start alphanumeric).
func ValidTag(s string) bool { return tagRe.MatchString(s) }

func getenv(k, def string) string {
	if v := strings.TrimSpace(os.Getenv(k)); v != "" {
		return v
	}
	return def
}

// parseDuration accepts "120" (seconds) or a Go duration ("2m", "90s").
func parseDuration(s string) (time.Duration, error) {
	s = strings.TrimSpace(s)
	if n, err := strconv.ParseFloat(s, 64); err == nil {
		if n < 0 {
			return 0, errors.New("must not be negative")
		}
		return time.Duration(n * float64(time.Second)), nil
	}
	d, err := time.ParseDuration(s)
	if err != nil {
		return 0, err
	}
	if d < 0 {
		return 0, errors.New("must not be negative")
	}
	return d, nil
}

func envDuration(k string, def time.Duration) (time.Duration, error) {
	v := strings.TrimSpace(os.Getenv(k))
	if v == "" {
		return def, nil
	}
	d, err := parseDuration(v)
	if err != nil {
		return 0, fmt.Errorf("%s=%q: %v", k, v, err)
	}
	return d, nil
}

func envBool(k string, def bool) bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(k))) {
	case "1", "true", "yes", "on":
		return true
	case "0", "false", "no", "off":
		return false
	}
	return def
}

// FromEnv builds a Config:
//
//	AI_PANEL_UPDATER_TOKEN        Bearer token (legacy: WATCHTOWER_HTTP_API_TOKEN); required
//	AI_PANEL_UPDATER_PROJECT_DIR  install dir (mounted at the same path as on the host); required
//	AI_PANEL_UPDATER_LISTEN       default :8080
//	AI_PANEL_UPDATER_STATE        default /state/updater-state.json
//	AI_PANEL_UPDATER_SERVICE      compose service, default gateway
//	AI_PANEL_UPDATER_CONTAINER    container name, default ai-panel-gateway
//	AI_PANEL_UPDATER_GATEWAY_URL  default http://gateway:8080
//	AI_PANEL_UPDATE_INTERVAL      seconds between automatic checks (default 21600)
//	AI_PANEL_UPDATE_POLICY        auto (default) | off
//	AI_PANEL_UPDATE_BACKUP        1 (default) | 0: back up the sqlite volume before switching
//	AI_PANEL_UPDATE_HEALTH_TIMEOUT seconds to wait for the new version to become healthy (default 120)
//	AI_PANEL_UPDATE_STABLE_SECONDS seconds of stable observation after healthy (default 15)
func FromEnv() (Config, error) {
	c := Config{
		Listen:      getenv("AI_PANEL_UPDATER_LISTEN", ":8080"),
		Token:       getenv("AI_PANEL_UPDATER_TOKEN", getenv("WATCHTOWER_HTTP_API_TOKEN", "")),
		ProjectDir:  getenv("AI_PANEL_UPDATER_PROJECT_DIR", ""),
		StatePath:   getenv("AI_PANEL_UPDATER_STATE", "/state/updater-state.json"),
		Service:     getenv("AI_PANEL_UPDATER_SERVICE", "gateway"),
		Container:   getenv("AI_PANEL_UPDATER_CONTAINER", "ai-panel-gateway"),
		GatewayURL:  strings.TrimRight(getenv("AI_PANEL_UPDATER_GATEWAY_URL", "http://gateway:8080"), "/"),
		Policy:      strings.ToLower(getenv("AI_PANEL_UPDATE_POLICY", "auto")),
		Backup:      envBool("AI_PANEL_UPDATE_BACKUP", true),
		BackupKeep:  10,
		StopTimeout: 45 * time.Second,
		KeepTags:    2,
	}
	var err error
	if c.Interval, err = envDuration("AI_PANEL_UPDATE_INTERVAL", 6*time.Hour); err != nil {
		return c, err
	}
	if c.Health, err = envDuration("AI_PANEL_UPDATE_HEALTH_TIMEOUT", 120*time.Second); err != nil {
		return c, err
	}
	if c.Stable, err = envDuration("AI_PANEL_UPDATE_STABLE_SECONDS", 15*time.Second); err != nil {
		return c, err
	}
	return c, c.Validate()
}

// Validate rejects configurations the updater cannot run safely with.
func (c Config) Validate() error {
	if len(c.Token) < 16 {
		return errors.New("AI_PANEL_UPDATER_TOKEN is missing or shorter than 16 characters")
	}
	if c.ProjectDir == "" || !strings.HasPrefix(c.ProjectDir, "/") || strings.ContainsAny(c.ProjectDir, "\x00\n") {
		return errors.New("AI_PANEL_UPDATER_PROJECT_DIR must be the absolute install directory")
	}
	if !nameRe.MatchString(c.Service) || !nameRe.MatchString(c.Container) {
		return errors.New("invalid service / container name")
	}
	switch c.Policy {
	case "auto", "off":
	default:
		return fmt.Errorf("AI_PANEL_UPDATE_POLICY must be auto or off, got %q", c.Policy)
	}
	if c.Policy == "auto" && c.Interval < time.Second {
		return errors.New("AI_PANEL_UPDATE_INTERVAL must be at least 1 second (or set AI_PANEL_UPDATE_POLICY=off)")
	}
	return nil
}
