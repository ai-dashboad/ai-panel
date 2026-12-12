package system

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	mw "github.com/ai-dashboad/ai-panel/backend/pkg/middleware"
	"github.com/ai-dashboad/ai-panel/backend/pkg/response"
	"gorm.io/gorm"
)

const (
	defaultUpdateRepo   = "ai-dashboad/ai-panel"
	defaultGitHubAPI    = "https://api.github.com"
	latestCacheTTL      = 6 * time.Hour
	latestFailureTTL    = 15 * time.Minute
	behindProbeEvery    = 10 * time.Minute // re-check GitHub at most this often while the cached latest is older than the running build
	latestFetchTimeout  = 4 * time.Second
	firstRequestWait    = 2 * time.Second
	releaseNotesMaxRune = 4000
	upgradeCallTimeout  = 15 * time.Minute
)

// BuildInfo is injected at link time (-X main.version=...) and passed in from main.
type BuildInfo struct {
	Version   string
	Commit    string
	BuildDate string
}

// VersionInfo is the payload of GET /api/v1/system/version.
type VersionInfo struct {
	Version          string `json:"version"`
	Commit           string `json:"commit"`
	BuildDate        string `json:"buildDate"`
	GoVersion        string `json:"goVersion"`
	LatestVersion    string `json:"latestVersion"`
	UpdateAvailable  bool   `json:"updateAvailable"`
	ReleaseURL       string `json:"releaseUrl"`
	ReleaseNotes     string `json:"releaseNotes"`
	CheckedAt        string `json:"checkedAt"`
	UpgradeSupported bool   `json:"upgradeSupported"`
	CheckEnabled     bool   `json:"updateCheckEnabled"`
	// UpgradeState is "" (never triggered / idle) or one of the updater states:
	// checking|pulling|backing_up|switching|verifying (in flight), upgraded, unchanged,
	// rolled_back (the new version failed verification and the previous one was restored) or
	// failed. The legacy Watchtower backend only reports running|unchanged|failed.
	UpgradeState   string `json:"upgradeState,omitempty"`
	UpgradeMessage string `json:"upgradeMessage,omitempty"` // reason for rolled_back / failed
	// UpgradeBackend is "updater" (health-gated, auto-rollback) or "watchtower" (legacy installs).
	UpgradeBackend    string `json:"upgradeBackend,omitempty"`
	UpgradeStartedAt  string `json:"upgradeStartedAt,omitempty"`
	UpgradeFinishedAt string `json:"upgradeFinishedAt,omitempty"`
	UpgradeFrom       string `json:"upgradeFrom,omitempty"`
	UpgradeTo         string `json:"upgradeTo,omitempty"`
}

type latestRelease struct {
	Version   string
	URL       string
	Notes     string
	CheckedAt time.Time
	OK        bool // false => cached failure
}

// VersionService serves build/version info, update checks and the console-triggered upgrade.
type VersionService struct {
	DB    *gorm.DB
	Build BuildInfo

	// Overridable for tests; NewVersionService fills these from the environment.
	Repo            string
	APIBase         string
	CheckEnabled    bool
	UpdaterURL      string // base URL of the AI Panel updater, e.g. http://updater:8080
	UpdaterToken    string
	WatchtowerURL   string // legacy (pre-updater installs): Watchtower's /v1/update endpoint
	WatchtowerToken string
	Mode            string
	HTTPClient      *http.Client

	updCache updaterCache

	mu            sync.Mutex
	cache         *latestRelease
	behindProbeAt time.Time // last forced refresh because the cached latest was older than the running build
	refreshing    bool
	refreshed     chan struct{}

	upgradeMu    sync.Mutex
	upgradeBusy  bool
	upgradeState string
	upgradeMsg   string
	// upgradeGrace is how long to wait after Watchtower returns before declaring "unchanged"
	// (Watchtower may still be about to stop this container). Tests shorten it.
	upgradeGrace time.Duration
}

// NewVersionService builds the service from environment:
//
//	AI_PANEL_UPDATE_REPO     owner/repo (default ai-dashboad/ai-panel)
//	AI_PANEL_UPDATE_API_BASE GitHub API base URL (GitHub Enterprise / mirror; default https://api.github.com)
//	AI_PANEL_UPDATE_CHECK    0/false disables GitHub release lookups
//	AI_PANEL_UPDATER_URL     e.g. http://updater:8080 (the health-gated updater, see docs/UPGRADE.md)
//	AI_PANEL_UPDATER_TOKEN   Bearer token for the updater (falls back to WATCHTOWER_HTTP_API_TOKEN)
//	WATCHTOWER_HTTP_API_URL  legacy: Watchtower's http://watchtower:8080/v1/update (used only when no updater is configured)
//	WATCHTOWER_HTTP_API_TOKEN
//	AI_PANEL_MODE            "demo" disables the upgrade endpoint
func NewVersionService(db *gorm.DB, b BuildInfo) *VersionService {
	if strings.TrimSpace(b.Version) == "" {
		b.Version = "dev"
	}
	repo := strings.TrimSpace(os.Getenv("AI_PANEL_UPDATE_REPO"))
	if repo == "" {
		repo = defaultUpdateRepo
	}
	enabled := true
	switch strings.ToLower(strings.TrimSpace(os.Getenv("AI_PANEL_UPDATE_CHECK"))) {
	case "0", "false", "no", "off":
		enabled = false
	}
	return &VersionService{
		DB:              db,
		Build:           b,
		Repo:            repo,
		APIBase:         envOr("AI_PANEL_UPDATE_API_BASE", defaultGitHubAPI),
		CheckEnabled:    enabled,
		UpdaterURL:      strings.TrimRight(strings.TrimSpace(os.Getenv("AI_PANEL_UPDATER_URL")), "/"),
		UpdaterToken:    envOr("AI_PANEL_UPDATER_TOKEN", strings.TrimSpace(os.Getenv("WATCHTOWER_HTTP_API_TOKEN"))),
		WatchtowerURL:   strings.TrimSpace(os.Getenv("WATCHTOWER_HTTP_API_URL")),
		WatchtowerToken: strings.TrimSpace(os.Getenv("WATCHTOWER_HTTP_API_TOKEN")),
		Mode:            strings.ToLower(strings.TrimSpace(os.Getenv("AI_PANEL_MODE"))),
	}
}

func envOr(k, def string) string {
	if v := strings.TrimSpace(os.Getenv(k)); v != "" {
		return v
	}
	return def
}

func (s *VersionService) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/system/version", s.getVersion)
	mux.HandleFunc("POST /api/v1/admin/system/upgrade", s.upgrade)
	mux.HandleFunc("GET /api/v1/admin/system/upgrade/status", s.upgradeStatus)
}

// Warm kicks off a background release lookup so the first console load has data.
// It never blocks the caller.
func (s *VersionService) Warm() {
	if !s.CheckEnabled || isDevVersion(s.Build.Version) {
		return
	}
	go func() {
		time.Sleep(5 * time.Second)
		s.refresh()
	}()
}

func (s *VersionService) client() *http.Client {
	if s.HTTPClient != nil {
		return s.HTTPClient
	}
	return &http.Client{Timeout: latestFetchTimeout}
}

func (s *VersionService) upgradeSupported() bool {
	return s.backend() != "" && s.Mode != "demo"
}

// backend is "updater", "watchtower" (legacy) or "" (no one-click upgrade configured).
func (s *VersionService) backend() string {
	switch {
	case s.UpdaterURL != "":
		return "updater"
	case s.WatchtowerURL != "":
		return "watchtower"
	}
	return ""
}

func (s *VersionService) getVersion(w http.ResponseWriter, r *http.Request) {
	// Admins can force a fresh GitHub lookup (?refresh=1); throttled to once per minute.
	if r.URL.Query().Get("refresh") == "1" && mw.IsAdmin(r.Context()) {
		s.invalidateIfOlderThan(time.Minute)
	}
	response.WriteOK(w, s.Info(r.Context()))
}

func (s *VersionService) invalidateIfOlderThan(d time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cache != nil && time.Since(s.cache.CheckedAt) > d {
		s.cache = nil
	}
}

// Info assembles the version payload. It never fails and is bounded in time.
func (s *VersionService) Info(ctx context.Context) VersionInfo {
	info := VersionInfo{
		Version:          s.Build.Version,
		Commit:           s.Build.Commit,
		BuildDate:        s.Build.BuildDate,
		GoVersion:        runtime.Version(),
		UpgradeSupported: s.upgradeSupported(),
		CheckEnabled:     s.CheckEnabled,
	}
	info.UpgradeBackend = s.backend()
	if info.UpgradeBackend == "updater" && s.Mode != "demo" {
		s.fillFromUpdater(ctx, &info)
	} else {
		s.upgradeMu.Lock()
		info.UpgradeState, info.UpgradeMessage = s.upgradeState, s.upgradeMsg
		s.upgradeMu.Unlock()
	}
	if !s.CheckEnabled {
		return info
	}
	rel := s.latest(ctx)
	if rel != nil && rel.OK {
		info.LatestVersion = rel.Version
		info.ReleaseURL = rel.URL
		info.ReleaseNotes = rel.Notes
		info.CheckedAt = rel.CheckedAt.UTC().Format(time.RFC3339)
		if !isDevVersion(s.Build.Version) && CompareSemver(rel.Version, s.Build.Version) > 0 {
			info.UpdateAvailable = true
		}
	}
	return info
}

// latest returns cached release info. Stale cache is served immediately while a
// background refresh runs; only a cold cache waits (bounded) for the first fetch.
func (s *VersionService) latest(ctx context.Context) *latestRelease {
	s.mu.Lock()
	c := s.cache
	s.mu.Unlock()

	if c != nil {
		ttl := latestCacheTTL
		if !c.OK {
			ttl = latestFailureTTL
		}
		age := time.Since(c.CheckedAt)
		// A cached "latest" that is older than the running build is provably stale (we upgraded after
		// it was fetched): refresh sooner than the normal TTL, but not more than once every behindProbeEvery.
		behindRunning := c.OK && !isDevVersion(s.Build.Version) && CompareSemver(c.Version, s.Build.Version) < 0
		if !(age > ttl) && behindRunning {
			s.mu.Lock()
			if time.Since(s.behindProbeAt) > behindProbeEvery && age > behindProbeEvery {
				s.behindProbeAt = time.Now()
				age = ttl + 1 // fall through to the refresh below
			}
			s.mu.Unlock()
		}
		if age > ttl {
			go s.refresh()
		}
		return c
	}
	ch := s.startRefresh()
	select {
	case <-ch:
	case <-time.After(firstRequestWait):
	case <-ctx.Done():
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cache
}

func (s *VersionService) startRefresh() <-chan struct{} {
	s.mu.Lock()
	if s.refreshing {
		ch := s.refreshed
		s.mu.Unlock()
		return ch
	}
	s.refreshing = true
	s.refreshed = make(chan struct{})
	ch := s.refreshed
	s.mu.Unlock()
	go func() {
		defer func() {
			s.mu.Lock()
			s.refreshing = false
			close(s.refreshed)
			s.mu.Unlock()
		}()
		s.fetchAndStore()
	}()
	return ch
}

// refresh runs a (deduplicated) lookup and waits for it.
func (s *VersionService) refresh() {
	<-s.startRefresh()
}

func (s *VersionService) fetchAndStore() {
	rel, err := s.fetchLatest()
	now := time.Now()
	s.mu.Lock()
	defer s.mu.Unlock()
	if err != nil {
		log.Printf("system: update check failed: %v", err)
		// keep a previously good value, but mark time so we back off
		if s.cache != nil && s.cache.OK {
			prev := *s.cache
			prev.CheckedAt = now.Add(-latestCacheTTL + latestFailureTTL)
			s.cache = &prev
			return
		}
		s.cache = &latestRelease{CheckedAt: now, OK: false}
		return
	}
	rel.CheckedAt = now
	rel.OK = true
	s.cache = rel
}

type ghRelease struct {
	TagName    string `json:"tag_name"`
	HTMLURL    string `json:"html_url"`
	Body       string `json:"body"`
	Draft      bool   `json:"draft"`
	Prerelease bool   `json:"prerelease"`
}

func (s *VersionService) fetchLatest() (*latestRelease, error) {
	ctx, cancel := context.WithTimeout(context.Background(), latestFetchTimeout)
	defer cancel()
	url := fmt.Sprintf("%s/repos/%s/releases/latest", strings.TrimRight(s.APIBase, "/"), s.Repo)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "ai-panel-gateway/"+s.Build.Version)
	resp, err := s.client().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf("github releases: HTTP %d", resp.StatusCode)
	}
	var gr ghRelease
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&gr); err != nil {
		return nil, err
	}
	if gr.TagName == "" || gr.Draft || gr.Prerelease {
		return nil, fmt.Errorf("github releases: no usable stable release")
	}
	if _, ok := parseSemver(gr.TagName); !ok {
		return nil, fmt.Errorf("github releases: tag %q is not semver", gr.TagName)
	}
	return &latestRelease{
		Version: strings.TrimPrefix(gr.TagName, "v"),
		URL:     gr.HTMLURL,
		Notes:   trimNotes(gr.Body),
	}, nil
}

func trimNotes(s string) string {
	s = strings.TrimSpace(strings.ReplaceAll(s, "\r\n", "\n"))
	r := []rune(s)
	if len(r) > releaseNotesMaxRune {
		return string(r[:releaseNotesMaxRune]) + "…"
	}
	return s
}

// ---- semver ----

type semver struct {
	major, minor, patch uint64
	pre                 []string
}

var semverRe = regexp.MustCompile(`^v?(\d+)\.(\d+)\.(\d+)(?:-([0-9A-Za-z.-]+))?(?:\+[0-9A-Za-z.-]+)?$`)

func parseSemver(v string) (semver, bool) {
	m := semverRe.FindStringSubmatch(strings.TrimSpace(v))
	if m == nil {
		return semver{}, false
	}
	var sv semver
	var err error
	if sv.major, err = strconv.ParseUint(m[1], 10, 64); err != nil {
		return semver{}, false
	}
	if sv.minor, err = strconv.ParseUint(m[2], 10, 64); err != nil {
		return semver{}, false
	}
	if sv.patch, err = strconv.ParseUint(m[3], 10, 64); err != nil {
		return semver{}, false
	}
	if m[4] != "" {
		sv.pre = strings.Split(m[4], ".")
	}
	return sv, true
}

func isDevVersion(v string) bool {
	v = strings.TrimSpace(v)
	if v == "" || v == "dev" {
		return true
	}
	_, ok := parseSemver(v)
	return !ok
}

// CompareSemver returns -1, 0, 1. Unparseable inputs compare as equal (0).
func CompareSemver(a, b string) int {
	x, ok1 := parseSemver(a)
	y, ok2 := parseSemver(b)
	if !ok1 || !ok2 {
		return 0
	}
	switch {
	case x.major != y.major:
		return cmpU(x.major, y.major)
	case x.minor != y.minor:
		return cmpU(x.minor, y.minor)
	case x.patch != y.patch:
		return cmpU(x.patch, y.patch)
	}
	// A version without prerelease outranks one with.
	switch {
	case len(x.pre) == 0 && len(y.pre) == 0:
		return 0
	case len(x.pre) == 0:
		return 1
	case len(y.pre) == 0:
		return -1
	}
	for i := 0; i < len(x.pre) && i < len(y.pre); i++ {
		if c := cmpPre(x.pre[i], y.pre[i]); c != 0 {
			return c
		}
	}
	return cmpU(uint64(len(x.pre)), uint64(len(y.pre)))
}

func cmpU(a, b uint64) int {
	if a < b {
		return -1
	}
	if a > b {
		return 1
	}
	return 0
}

func cmpPre(a, b string) int {
	an, aerr := strconv.ParseUint(a, 10, 64)
	bn, berr := strconv.ParseUint(b, 10, 64)
	switch {
	case aerr == nil && berr == nil:
		return cmpU(an, bn)
	case aerr == nil:
		return -1 // numeric < alphanumeric
	case berr == nil:
		return 1
	}
	return strings.Compare(a, b)
}
