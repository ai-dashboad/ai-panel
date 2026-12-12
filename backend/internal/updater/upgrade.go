package updater

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ErrBusy is returned when an upgrade is already running.
var ErrBusy = errors.New("an upgrade is already in progress")

// Request describes one upgrade run.
type Request struct {
	Version string // optional image tag to move to ("" = follow the configured tag)
	Trigger string // "manual" | "auto"
}

// Prober checks the gateway over the shared network.
type Prober interface {
	// Healthz returns the HTTP status of GET /healthz.
	Healthz(ctx context.Context) (int, error)
	// Version returns the version reported by GET /api/v1/system/version.
	Version(ctx context.Context) (string, error)
}

// HTTPProber is the production Prober.
type HTTPProber struct {
	Base   string
	Client *http.Client
}

func (p HTTPProber) client() *http.Client {
	if p.Client != nil {
		return p.Client
	}
	return &http.Client{Timeout: 2 * time.Second}
}

func (p HTTPProber) get(ctx context.Context, path string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.Base+path, nil)
	if err != nil {
		return nil, err
	}
	return p.client().Do(req)
}

func (p HTTPProber) Healthz(ctx context.Context) (int, error) {
	resp, err := p.get(ctx, "/healthz")
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	return resp.StatusCode, nil
}

func (p HTTPProber) Version(ctx context.Context) (string, error) {
	resp, err := p.get(ctx, "/api/v1/system/version")
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("version endpoint: HTTP %d", resp.StatusCode)
	}
	var env struct {
		Data struct {
			Version string `json:"version"`
		} `json:"data"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&env); err != nil {
		return "", err
	}
	return env.Data.Version, nil
}

// Updater runs upgrades. Construct with New.
type Updater struct {
	Cfg    Config
	D      *Docker
	Store  *Store
	Probe  Prober
	Poll   time.Duration // health poll interval (default 500ms)
	NonOK  time.Duration // how long /healthz may answer non-200 before failing fast (default 10s)
	Now    func() time.Time
	Logger func(format string, args ...any) // optional extra sink (stderr)

	mu   sync.Mutex
	busy bool
	pre  Status // status before an automatic run began (guarded by the busy flag)
}

// New wires an Updater with production defaults.
func New(cfg Config, r Runner, store *Store) *Updater {
	return &Updater{
		Cfg:   cfg,
		D:     &Docker{R: r, ProjectDir: cfg.ProjectDir, Service: cfg.Service},
		Store: store,
		Probe: HTTPProber{Base: cfg.GatewayURL},
		Poll:  500 * time.Millisecond,
		NonOK: 10 * time.Second,
		Now:   time.Now,
	}
}

func (u *Updater) logf(format string, args ...any) {
	u.Store.Logf(format, args...)
	if u.Logger != nil {
		u.Logger(format, args...)
	}
}

func (u *Updater) tryAcquire() bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.busy {
		return false
	}
	u.busy = true
	return true
}

func (u *Updater) release() {
	u.mu.Lock()
	u.busy = false
	u.mu.Unlock()
}

// Busy reports whether an upgrade is running.
func (u *Updater) Busy() bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.busy
}

// Start validates the request and runs the upgrade in the background. ErrBusy => HTTP 409.
func (u *Updater) Start(req Request) error {
	if req.Version != "" && !ValidTag(req.Version) {
		return fmt.Errorf("invalid version %q: only letters, digits, '.', '_' and '-' are allowed", req.Version)
	}
	if req.Trigger == "" {
		req.Trigger = "manual"
	}
	if !u.tryAcquire() {
		return ErrBusy
	}
	// Reflect the new run immediately so a client polling right after the 202 never sees a stale result.
	u.begin(req)
	go func() {
		defer u.release()
		u.run(context.Background(), req)
	}()
	return nil
}

// Run executes an upgrade synchronously (scheduler, tests).
func (u *Updater) Run(ctx context.Context, req Request) (State, error) {
	if req.Version != "" && !ValidTag(req.Version) {
		return StateFailed, fmt.Errorf("invalid version %q", req.Version)
	}
	if req.Trigger == "" {
		req.Trigger = "manual"
	}
	if !u.tryAcquire() {
		return "", ErrBusy
	}
	defer u.release()
	u.begin(req)
	return u.run(ctx, req), nil
}

func (u *Updater) begin(req Request) {
	now := u.Now().UTC()
	if req.Trigger == "auto" {
		// remembered so a periodic "nothing new" check does not erase the visible result of the last real upgrade
		u.pre = u.Store.Snapshot()
	}
	u.Store.Update(func(st *Status) {
		st.State = StateChecking
		st.Trigger = req.Trigger
		st.RequestedVersion = req.Version
		st.From, st.To = nil, nil
		st.StartedAt = &now
		st.FinishedAt = nil
		st.Error = ""
		st.ContainerLogs = nil
		st.Backup = ""
	})
	if req.Trigger == "auto" {
		u.Store.Logf("periodic check started")
	} else if req.Version != "" {
		u.Store.Logf("manual upgrade requested (version %s)", req.Version)
	} else {
		u.Store.Logf("manual upgrade requested")
	}
}

func (u *Updater) finish(st State, errMsg string) State {
	now := u.Now().UTC()
	u.Store.Update(func(s *Status) {
		s.State = st
		s.FinishedAt = &now
		s.Error = errMsg
		s.LastCheckAt = &now
	})
	if errMsg != "" {
		u.logf("%s: %s", st, errMsg)
	} else {
		u.logf("state → %s", st)
	}
	return st
}

func (u *Updater) fail(msg string) State { return u.finish(StateFailed, msg) }

func (u *Updater) tagRollback(ctx context.Context, oldRef string, id string) {
	if _, err := u.D.docker(ctx, nil, "tag", id, oldRef); err != nil {
		u.logf("warning: could not restore tag %s: %v", oldRef, err)
	}
}

// run is the upgrade algorithm. The caller holds the busy flag and has called begin.
func (u *Updater) run(ctx context.Context, req Request) State {
	d := u.D

	cur, err := d.InspectContainer(ctx, u.Cfg.Container)
	if err != nil {
		return u.preFail(req, fmt.Sprintf("cannot inspect gateway container %q: %v", u.Cfg.Container, err))
	}
	oldRef, err := d.ComposeImage(ctx, "")
	if err != nil {
		return u.preFail(req, "cannot resolve the gateway image from the compose file: "+err.Error())
	}
	targetRef := oldRef
	if req.Version != "" {
		if targetRef, err = d.ComposeImage(ctx, req.Version); err != nil {
			return u.fail("cannot resolve the gateway image for version " + req.Version + ": " + err.Error())
		}
		if !strings.HasSuffix(targetRef, ":"+req.Version) {
			return u.fail("the compose file does not take its image tag from AI_PANEL_VERSION, cannot switch to " + req.Version)
		}
	}
	oldImg, err := d.InspectImage(ctx, cur.ImageID)
	if err != nil {
		return u.preFail(req, "cannot inspect the running image: "+err.Error())
	}
	from := ImageInfo{ImageID: cur.ImageID, Digest: oldImg.Digest(), Ref: cur.ImageRef, Version: oldImg.Version}
	if v := u.reportedVersion(ctx, cur); v != "" {
		from.Version = v
	}
	u.Store.Update(func(s *Status) { s.From = &from })
	u.logf("current: %s (%s) image %s", orDash(from.Version), cur.ImageRef, short(cur.ImageID))

	// --- pull -------------------------------------------------------------------------------
	u.Store.SetState(StatePulling)
	u.logf("docker compose pull %s (%s)", u.Cfg.Service, targetRef)
	if _, err := d.compose(ctx, versionEnv(req.Version), "pull", u.Cfg.Service); err != nil {
		return u.preFail(req, "pull failed: "+err.Error())
	}
	newImg, err := d.InspectImage(ctx, targetRef)
	if err != nil {
		return u.preFail(req, "pulled image not found locally: "+err.Error())
	}
	to := ImageInfo{ImageID: newImg.ID, Digest: newImg.Digest(), Ref: targetRef, Version: newImg.Version}
	u.Store.Update(func(s *Status) { s.To = &to })

	// A pull of the same tag re-points it at the new image; undo that whenever we do not switch,
	// so a later `docker compose up` cannot silently pick the unverified image.
	tagMoved := targetRef == oldRef && newImg.ID != cur.ImageID
	restoreTag := func() {
		if tagMoved {
			u.tagRollback(ctx, oldRef, cur.ImageID)
		}
	}

	if newImg.ID == cur.ImageID {
		u.logf("already running the newest image for %s (%s)", targetRef, short(newImg.ID))
		return u.noop(req, StateUnchanged)
	}
	u.logf("new image %s (%s) differs from running %s", short(newImg.ID), orDash(to.Version), short(cur.ImageID))
	if bad, ok := u.Store.IsBad(newImg.ID, to.Digest); ok && req.Trigger == "auto" {
		u.logf("skipping automatic upgrade: this image failed verification on %s (%s); trigger a manual upgrade to retry", bad.At.Format(time.RFC3339), bad.Reason)
		restoreTag()
		return u.noop(req, StateUnchanged)
	}

	stoppedByUs := false
	abort := func(msg string) State {
		restoreTag()
		if stoppedByUs {
			if _, err := d.compose(ctx, nil, "start", u.Cfg.Service); err != nil {
				u.logf("warning: could not restart the gateway: %v", err)
			}
		}
		return u.fail(msg)
	}

	// --- backup -----------------------------------------------------------------------------
	if u.Cfg.Backup {
		u.Store.SetState(StateBackingUp)
		file, stopped, err := u.backup(ctx, cur)
		stoppedByUs = stopped
		if err != nil {
			return abort("backup failed, upgrade aborted (the running version was not changed): " + err.Error())
		}
		if file != "" {
			u.Store.Update(func(s *Status) { s.Backup = file })
			u.logf("backup written: backups/%s", file)
		}
	}

	// --- protect the rollback point ----------------------------------------------------------
	var rollbackRef string
	if repo, ok := repoOf(oldRef); ok {
		rollbackRef = repo + ":rollback-" + u.Now().UTC().Format("20060102-150405")
		if _, err := d.docker(ctx, nil, "tag", cur.ImageID, rollbackRef); err != nil {
			return abort("cannot protect the previous image with a rollback tag: " + err.Error())
		}
		u.logf("rollback point: %s → %s", rollbackRef, short(cur.ImageID))
	} else {
		u.logf("warning: image reference %s is pinned by digest; no rollback tag was created", oldRef)
	}

	// --- switch -----------------------------------------------------------------------------
	u.Store.SetState(StateSwitching)
	u.logf("docker compose up -d --no-deps %s", u.Cfg.Service)
	if _, err := d.compose(ctx, versionEnv(req.Version), "up", "-d", "--no-deps", "--pull", "never", u.Cfg.Service); err != nil {
		return u.rollback(ctx, req, cur, from, to, oldRef, rollbackRef, "switching failed: "+err.Error())
	}

	// --- verify -----------------------------------------------------------------------------
	u.Store.SetState(StateVerifying)
	if err := u.gate(ctx, expectation{ImageID: newImg.ID, PrevContainerID: cur.ID, Version: to.Version}); err != nil {
		return u.rollback(ctx, req, cur, from, to, oldRef, rollbackRef, err.Error())
	}

	if req.Version != "" {
		if err := setEnvVar(filepath.Join(u.Cfg.ProjectDir, ".env"), "AI_PANEL_VERSION", req.Version); err != nil {
			u.logf("warning: upgrade succeeded but AI_PANEL_VERSION could not be saved to .env (%v); run: AI_PANEL_VERSION=%s ai-panel upgrade", err, req.Version)
		} else {
			u.logf("AI_PANEL_VERSION=%s saved to .env", req.Version)
		}
	}
	u.pruneRollbackTags(ctx, oldRef)
	return u.finish(StateUpgraded, "")
}

// noop ends a run that changed nothing. Automatic runs restore the previous visible result.
func (u *Updater) noop(req Request, st State) State {
	now := u.Now().UTC()
	if req.Trigger == "auto" {
		u.restorePre(now)
		u.logf("periodic check: nothing to do")
		return st
	}
	return u.finish(st, "")
}

// restorePre puts back the result that was visible before an automatic run began.
func (u *Updater) restorePre(now time.Time) {
	p := u.pre
	u.Store.Update(func(s *Status) {
		s.State, s.Trigger, s.RequestedVersion = p.State, p.Trigger, p.RequestedVersion
		s.From, s.To = p.From, p.To
		s.StartedAt, s.FinishedAt = p.StartedAt, p.FinishedAt
		s.Error, s.ContainerLogs, s.Backup = p.Error, p.ContainerLogs, p.Backup
		s.LastCheckAt = &now
	})
}

// preFail reports a failure that happened before anything was changed. A periodic run only
// logs it (a registry blip must not paint the console red); a manual run shows it.
func (u *Updater) preFail(req Request, msg string) State {
	if req.Trigger == "auto" {
		u.logf("periodic check failed: %s", msg)
		u.restorePre(u.Now().UTC())
		return StateUnchanged
	}
	return u.fail(msg)
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

func short(id string) string {
	id = strings.TrimPrefix(id, "sha256:")
	if len(id) > 12 {
		return id[:12]
	}
	return id
}

var semverLike = regexp.MustCompile(`^v?\d+\.\d+\.\d+`)

func normVersion(v string) string { return strings.TrimPrefix(strings.TrimSpace(v), "v") }

// reportedVersion asks the running gateway for its version (best effort).
func (u *Updater) reportedVersion(ctx context.Context, c *ContainerInfo) string {
	if !c.Running {
		return ""
	}
	cctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	v, err := u.Probe.Version(cctx)
	if err != nil {
		return ""
	}
	return v
}

type expectation struct {
	ImageID         string
	PrevContainerID string
	Version         string // "" or non-semver => not checked
}

// gate is the health gate: the new container must become healthy, report the expected version
// and then stay stable for Cfg.Stable. Crash loops and restarts fail immediately.
func (u *Updater) gate(ctx context.Context, e expectation) error {
	cfg := u.Cfg
	start := u.Now()
	deadline := start.Add(cfg.Health)
	checkVersion := e.Version != "" && semverLike.MatchString(e.Version)
	var (
		base         *ContainerInfo
		notRunning   time.Time
		nonOKSince   time.Time
		lastStatus   = "container not found"
		versionSeen  string
		healthyPhase bool
	)
	observe := func() (fatal error) {
		c, err := u.D.InspectContainer(ctx, cfg.Container)
		if err != nil {
			if errors.Is(err, errNoSuchObject) {
				lastStatus = "container missing"
				if base != nil {
					return errors.New("the gateway container disappeared during verification")
				}
				return nil
			}
			lastStatus = "docker inspect failed: " + err.Error()
			return nil
		}
		if e.PrevContainerID != "" && c.ID == e.PrevContainerID {
			// Still the container from before the switch (compose has not replaced it yet or did not).
			lastStatus = "old container still present"
			if u.Now().Sub(start) > 20*time.Second {
				return errors.New("the gateway container was not replaced by docker compose")
			}
			return nil
		}
		if c.ImageID != e.ImageID {
			return fmt.Errorf("the gateway container runs image %s, expected %s", short(c.ImageID), short(e.ImageID))
		}
		if base == nil {
			base = c
			u.logf("new container %s started (restarts=%d)", short(c.ID), c.RestartCount)
		}
		if c.ID != base.ID {
			return errors.New("the gateway container was replaced during verification")
		}
		if c.RestartCount > base.RestartCount {
			return fmt.Errorf("crash loop: the container restarted %d time(s) (last exit code %d)", c.RestartCount-base.RestartCount, c.ExitCode)
		}
		lastStatus = fmt.Sprintf("status=%s health=%s", c.Status, orDash(c.Health))
		if !c.Running {
			if c.Restarting {
				return fmt.Errorf("crash loop: the container is restarting (last exit code %d)", c.ExitCode)
			}
			if notRunning.IsZero() {
				notRunning = u.Now()
			} else if u.Now().Sub(notRunning) > 3*time.Second {
				return fmt.Errorf("the container exited with code %d", c.ExitCode)
			}
			return nil
		}
		notRunning = time.Time{}
		if c.Health == "unhealthy" {
			return errors.New("the container health check reports unhealthy")
		}
		code, herr := u.Probe.Healthz(ctx)
		if herr != nil {
			nonOKSince = time.Time{}
			lastStatus += " /healthz unreachable"
			healthyPhase = false
			return nil
		}
		if code != http.StatusOK {
			lastStatus += fmt.Sprintf(" /healthz HTTP %d", code)
			healthyPhase = false
			if nonOKSince.IsZero() {
				nonOKSince = u.Now()
			} else if u.Now().Sub(nonOKSince) > u.NonOK {
				return fmt.Errorf("/healthz answered HTTP %d for more than %s", code, u.NonOK)
			}
			return nil
		}
		nonOKSince = time.Time{}
		if c.Health == "starting" {
			lastStatus += " (waiting for docker health check)"
			healthyPhase = false
			return nil
		}
		if checkVersion {
			v, verr := u.Probe.Version(ctx)
			if verr != nil {
				lastStatus += " version unavailable"
				healthyPhase = false
				return nil
			}
			versionSeen = v
			if normVersion(v) != normVersion(e.Version) {
				return fmt.Errorf("version mismatch: the gateway reports %q, expected %q", v, e.Version)
			}
		}
		healthyPhase = true
		return nil
	}

	sleep := func() error {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(u.Poll):
			return nil
		}
	}

	// phase 1: wait for healthy
	for !healthyPhase {
		if err := observe(); err != nil {
			u.logf("verification failed: %v", err)
			return err
		}
		if healthyPhase {
			break
		}
		if u.Now().After(deadline) {
			err := fmt.Errorf("not healthy within %s (%s)", cfg.Health, lastStatus)
			u.logf("verification failed: %v", err)
			return err
		}
		if err := sleep(); err != nil {
			return err
		}
	}
	u.logf("healthy after %s (version %s); observing stability for %s", u.Now().Sub(start).Round(100*time.Millisecond), orDash(versionSeen), cfg.Stable)

	// phase 2: stability window
	until := u.Now().Add(cfg.Stable)
	bad := 0
	for u.Now().Before(until) {
		if err := sleep(); err != nil {
			return err
		}
		healthyPhase = true
		if err := observe(); err != nil {
			u.logf("verification failed: %v", err)
			return err
		}
		if !healthyPhase {
			bad++
			if bad >= 3 {
				err := fmt.Errorf("the gateway became unhealthy again after starting (%s)", lastStatus)
				u.logf("verification failed: %v", err)
				return err
			}
		} else {
			bad = 0
		}
	}
	u.logf("stable for %s", cfg.Stable)
	return nil
}

// rollback restores the previous image and verifies it. It always ends in rolled_back or failed.
func (u *Updater) rollback(ctx context.Context, req Request, cur *ContainerInfo, from, to ImageInfo, oldRef, rollbackRef, reason string) State {
	d := u.D
	u.logf("ROLLBACK: %s", reason)
	// capture what the new version printed before the container is replaced
	var tail []string
	if out, err := d.R.RunCombined(ctx, nil, "docker", "logs", "--tail", strconv.Itoa(maxContainerLog), u.Cfg.Container); err == nil || out != "" {
		for _, l := range strings.Split(strings.TrimRight(out, "\n"), "\n") {
			if strings.TrimSpace(l) != "" {
				tail = append(tail, u.Store.Scrub(l))
			}
		}
		if len(tail) > maxContainerLog {
			tail = tail[len(tail)-maxContainerLog:]
		}
	}
	failedID := ""
	if c, err := d.InspectContainer(ctx, u.Cfg.Container); err == nil {
		failedID = c.ID
	}
	u.Store.Update(func(s *Status) { s.ContainerLogs = tail })
	u.Store.AddBad(BadImage{ImageID: to.ImageID, Digest: to.Digest, Version: to.Version, Reason: reason, At: u.Now().UTC()})

	manual := fmt.Sprintf("AI_PANEL_VERSION=%s ai-panel upgrade", orDefault(from.Version, "<previous tag>"))
	u.Store.SetState(StateSwitching)
	if _, err := d.docker(ctx, nil, "tag", cur.ImageID, oldRef); err != nil {
		return u.fail(fmt.Sprintf("new version failed (%s) and the previous image could not be re-tagged (%v). Manual action needed: %s", reason, err, manual))
	}
	u.logf("rolling back: %s → %s", oldRef, short(cur.ImageID))
	if _, err := d.compose(ctx, nil, "up", "-d", "--no-deps", "--pull", "never", u.Cfg.Service); err != nil {
		return u.fail(fmt.Sprintf("new version failed (%s) and the automatic rollback could not start the previous version (%v). Manual action needed: %s", reason, err, manual))
	}
	u.Store.SetState(StateVerifying)
	if err := u.gate(ctx, expectation{ImageID: cur.ImageID, PrevContainerID: failedID, Version: from.Version}); err != nil {
		return u.fail(fmt.Sprintf("new version failed (%s) and the previous version did not become healthy after the rollback (%v). Manual action needed: %s", reason, err, manual))
	}
	u.pruneRollbackTags(ctx, oldRef)
	return u.finish(StateRolledBack, reason)
}

func orDefault(s, def string) string {
	if s == "" {
		return def
	}
	return s
}

// ---- backup -------------------------------------------------------------------------------------

// backup stops the gateway (graceful drain), copies the sqlite data volume into
// <project>/backups and keeps the newest Cfg.BackupKeep archives. stopped reports whether the
// gateway was stopped (the caller must restart it when the upgrade is aborted).
func (u *Updater) backup(ctx context.Context, cur *ContainerInfo) (file string, stopped bool, err error) {
	for _, e := range cur.Env {
		if v, ok := strings.CutPrefix(e, "DATABASE_DRIVER="); ok && v != "" && v != "sqlite" {
			u.logf("backup skipped: database driver is %q (external database — back it up with your own tooling)", v)
			return "", false, nil
		}
	}
	if cur.DataVolume == "" {
		u.logf("backup skipped: no named volume is mounted at /data")
		return "", false, nil
	}
	dir := filepath.Join(u.Cfg.ProjectDir, "backups")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", false, err
	}
	name := "ai-panel-data-" + u.Now().UTC().Format("20060102-150405") + ".tar.gz"
	u.logf("stopping the gateway for a consistent backup (up to %s to drain streams)", u.Cfg.StopTimeout)
	stopSecs := strconv.Itoa(int(u.Cfg.StopTimeout.Seconds()))
	if _, err := u.D.compose(ctx, nil, "stop", "-t", stopSecs, u.Cfg.Service); err != nil {
		// it may or may not have stopped; make sure the caller restarts it on abort
		return "", true, fmt.Errorf("could not stop the gateway: %w", err)
	}
	stopped = true
	if _, err := u.D.docker(ctx, nil, "run", "--rm", "--entrypoint", "tar",
		"-v", cur.DataVolume+":/data:ro", "-v", dir+":/backup", cur.ImageID,
		"czf", "/backup/"+name, "-C", "/data", "."); err != nil {
		return "", stopped, err
	}
	full := filepath.Join(dir, name)
	fi, err := os.Stat(full)
	if err != nil || fi.Size() == 0 {
		return "", stopped, errors.New("the backup archive is missing or empty")
	}
	_ = os.Chmod(full, 0o600)
	pruneBackups(dir, u.Cfg.BackupKeep)
	return name, stopped, nil
}

func pruneBackups(dir string, keep int) {
	m, _ := filepath.Glob(filepath.Join(dir, "ai-panel-data-*.tar.gz"))
	sort.Strings(m) // names embed a UTC timestamp
	if len(m) > keep {
		for _, f := range m[:len(m)-keep] {
			_ = os.Remove(f)
		}
	}
}

// pruneRollbackTags keeps the newest Cfg.KeepTags "<repo>:rollback-*" tags and untags the rest.
func (u *Updater) pruneRollbackTags(ctx context.Context, oldRef string) {
	repo, ok := repoOf(oldRef)
	if !ok {
		return
	}
	out, err := u.D.docker(ctx, nil, "image", "ls", repo, "--format", "{{.Tag}}")
	if err != nil {
		return
	}
	var tags []string
	for _, t := range strings.Fields(out) {
		if strings.HasPrefix(t, "rollback-") && ValidTag(t) {
			tags = append(tags, t)
		}
	}
	sort.Sort(sort.Reverse(sort.StringSlice(tags)))
	for i, t := range tags {
		if i >= u.Cfg.KeepTags {
			_, _ = u.D.docker(ctx, nil, "image", "rm", repo+":"+t)
		}
	}
}

// setEnvVar rewrites KEY=value in an env file atomically (other lines untouched).
func setEnvVar(path, key, value string) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	fi, err := os.Stat(path)
	if err != nil {
		return err
	}
	var out []string
	found := false
	for _, l := range strings.Split(strings.TrimRight(string(b), "\n"), "\n") {
		if strings.HasPrefix(l, key+"=") {
			if !found {
				out = append(out, key+"="+value)
			}
			found = true
			continue
		}
		out = append(out, l)
	}
	if !found {
		out = append(out, key+"="+value)
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".env.*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.WriteString(strings.Join(out, "\n") + "\n"); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Chmod(fi.Mode().Perm()); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
