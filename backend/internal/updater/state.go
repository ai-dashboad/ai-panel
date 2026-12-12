package updater

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

// State is the upgrade state machine exposed by GET /v1/status.
type State string

const (
	StateIdle       State = "idle"
	StateChecking   State = "checking"
	StatePulling    State = "pulling"
	StateBackingUp  State = "backing_up"
	StateSwitching  State = "switching"
	StateVerifying  State = "verifying"
	StateUpgraded   State = "upgraded"
	StateUnchanged  State = "unchanged"
	StateRolledBack State = "rolled_back"
	StateFailed     State = "failed"
)

// Active reports whether an upgrade is in flight.
func (s State) Active() bool {
	switch s {
	case StateChecking, StatePulling, StateBackingUp, StateSwitching, StateVerifying:
		return true
	}
	return false
}

const (
	maxLogLines     = 200
	maxContainerLog = 30
	maxLineLen      = 400
	maxBadImages    = 20
)

// ImageInfo identifies one side of an upgrade.
type ImageInfo struct {
	Version string `json:"version,omitempty"`
	ImageID string `json:"imageId,omitempty"`
	Digest  string `json:"digest,omitempty"`
	Ref     string `json:"ref,omitempty"`
}

// BadImage remembers an image that failed verification so automatic upgrades never retry it.
type BadImage struct {
	ImageID string    `json:"imageId"`
	Digest  string    `json:"digest,omitempty"`
	Version string    `json:"version,omitempty"`
	Reason  string    `json:"reason"`
	At      time.Time `json:"at"`
}

// Status is the persisted + served snapshot.
type Status struct {
	State            State      `json:"state"`
	Trigger          string     `json:"trigger,omitempty"` // manual | auto
	RequestedVersion string     `json:"requestedVersion,omitempty"`
	From             *ImageInfo `json:"from,omitempty"`
	To               *ImageInfo `json:"to,omitempty"`
	StartedAt        *time.Time `json:"startedAt,omitempty"`
	FinishedAt       *time.Time `json:"finishedAt,omitempty"`
	Error            string     `json:"error,omitempty"`
	ContainerLogs    []string   `json:"containerLogs,omitempty"` // tail of the failed new container
	Backup           string     `json:"backup,omitempty"`        // file name of the pre-upgrade backup
	Logs             []string   `json:"logs"`
	BadImages        []BadImage `json:"badImages,omitempty"`
	LastCheckAt      *time.Time `json:"lastCheckAt,omitempty"`
	NextCheckAt      *time.Time `json:"nextCheckAt,omitempty"`

	// Static facts about this updater (not persisted meaningfully; refreshed on start).
	UpdaterVersion string `json:"updaterVersion"`
	Policy         string `json:"policy"`
	IntervalSec    int    `json:"intervalSeconds"`
	Backups        bool   `json:"backups"`
	HealthTimeout  int    `json:"healthTimeoutSeconds"`
}

// Store keeps the status in memory and mirrors it to a JSON file (atomic rename) so the last
// result survives an updater restart.
type Store struct {
	mu     sync.Mutex
	path   string
	st     Status
	redact []string
	now    func() time.Time
}

// OpenStore loads path if present. An upgrade that was in flight when the process died is
// reported as failed/interrupted: its outcome is unknown.
func OpenStore(path string, redact ...string) (*Store, error) {
	s := &Store{path: path, now: time.Now}
	for _, r := range redact {
		if len(r) >= 8 {
			s.redact = append(s.redact, r)
		}
	}
	s.st = Status{State: StateIdle, Logs: []string{}}
	if path == "" {
		return s, nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, fmt.Errorf("state dir: %w", err)
	}
	b, err := os.ReadFile(path)
	switch {
	case err == nil:
		var loaded Status
		if jerr := json.Unmarshal(b, &loaded); jerr == nil {
			s.st = loaded
			if s.st.Logs == nil {
				s.st.Logs = []string{}
			}
		}
	case !os.IsNotExist(err):
		return nil, fmt.Errorf("read state: %w", err)
	}
	if s.st.State.Active() {
		prev := s.st.State
		t := s.now().UTC()
		s.st.State = StateFailed
		s.st.FinishedAt = &t
		s.st.Error = fmt.Sprintf("the updater restarted while the upgrade was in state %q; the outcome is unknown. Check `ai-panel status`; to retry run the upgrade again", prev)
		s.appendLogLocked("updater restarted mid-upgrade (was " + string(prev) + ")")
	}
	if err := s.saveLocked(); err != nil {
		return nil, fmt.Errorf("write state: %w", err)
	}
	return s, nil
}

var secretRe = regexp.MustCompile(`(?i)((?:jwt_secret|secret|token|password|passwd|api[_-]?key|authorization)\s*[=:]\s*)\S+`)

// Scrub removes the configured secrets and obvious KEY=value secrets from a log line and bounds it.
func (s *Store) Scrub(line string) string {
	for _, r := range s.redact {
		line = strings.ReplaceAll(line, r, "***")
	}
	line = secretRe.ReplaceAllString(line, "${1}***")
	line = strings.Map(func(r rune) rune {
		if r == '\t' {
			return ' '
		}
		if r < 0x20 {
			return -1
		}
		return r
	}, line)
	if len(line) > maxLineLen {
		line = line[:maxLineLen] + "…"
	}
	return line
}

func (s *Store) appendLogLocked(line string) {
	line = s.Scrub(line)
	s.st.Logs = append(s.st.Logs, s.now().UTC().Format("15:04:05")+" "+line)
	if n := len(s.st.Logs); n > maxLogLines {
		s.st.Logs = append([]string(nil), s.st.Logs[n-maxLogLines:]...)
	}
}

func (s *Store) saveLocked() error {
	if s.path == "" {
		return nil
	}
	b, err := json.MarshalIndent(&s.st, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

// Update mutates the status under the lock and persists it. Persistence errors are non-fatal
// (the in-memory status stays authoritative) but are surfaced in the log buffer.
func (s *Store) Update(fn func(*Status)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	fn(&s.st)
	if err := s.saveLocked(); err != nil {
		s.appendLogLocked("warning: could not persist state: " + err.Error())
	}
}

// Logf appends a timestamped, scrubbed line to the status log.
func (s *Store) Logf(format string, args ...any) {
	line := fmt.Sprintf(format, args...)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.appendLogLocked(line)
	_ = s.saveLocked()
}

// SetState moves the state machine (and logs the transition).
func (s *Store) SetState(st State) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.st.State = st
	s.appendLogLocked("state → " + string(st))
	_ = s.saveLocked()
}

// Snapshot returns a deep copy safe to marshal.
func (s *Store) Snapshot() Status {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.st
	c.Logs = append([]string{}, s.st.Logs...)
	c.ContainerLogs = append([]string(nil), s.st.ContainerLogs...)
	c.BadImages = append([]BadImage(nil), s.st.BadImages...)
	if s.st.From != nil {
		f := *s.st.From
		c.From = &f
	}
	if s.st.To != nil {
		t := *s.st.To
		c.To = &t
	}
	return c
}

// IsBad reports whether the image (by id or digest) previously failed verification.
func (s *Store) IsBad(imageID, digest string) (BadImage, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, b := range s.st.BadImages {
		if (imageID != "" && b.ImageID == imageID) || (digest != "" && b.Digest != "" && b.Digest == digest) {
			return b, true
		}
	}
	return BadImage{}, false
}

// AddBad records a failed image (bounded list, newest last).
func (s *Store) AddBad(b BadImage) {
	s.Update(func(st *Status) {
		for _, x := range st.BadImages {
			if x.ImageID == b.ImageID {
				return
			}
		}
		st.BadImages = append(st.BadImages, b)
		if n := len(st.BadImages); n > maxBadImages {
			st.BadImages = st.BadImages[n-maxBadImages:]
		}
	})
}
