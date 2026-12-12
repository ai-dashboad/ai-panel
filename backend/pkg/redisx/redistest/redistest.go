// Package redistest starts a throw-away real redis-server for tests (random port, temp dir).
// Tests that need it are skipped when no redis-server binary can be found.
package redistest

import (
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

// Server is one redis-server child process.
type Server struct {
	t    testing.TB
	bin  string
	port int
	dir  string
	cmd  *exec.Cmd
	done chan struct{}
}

func findBinary() string {
	if p := os.Getenv("AI_PANEL_REDIS_SERVER_BIN"); p != "" {
		if _, err := os.Stat(p); err == nil {
			return p
		}
		return "" // explicitly configured but missing: skip rather than silently use another binary
	}
	if p, err := exec.LookPath("redis-server"); err == nil {
		return p
	}
	for _, p := range []string{"/opt/homebrew/bin/redis-server", "/usr/local/bin/redis-server", "/usr/bin/redis-server"} {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return ""
}

// Start launches redis-server on a free port and stops it when the test ends.
// It calls t.Skip when the binary is not installed.
func Start(t testing.TB) *Server {
	t.Helper()
	bin := findBinary()
	if bin == "" {
		t.Skip("redis-server not found (install redis or set AI_PANEL_REDIS_SERVER_BIN); skipping Redis integration test")
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := l.Addr().(*net.TCPAddr).Port
	_ = l.Close()
	s := &Server{t: t, bin: bin, port: port, dir: t.TempDir()}
	s.launch()
	t.Cleanup(s.Stop)
	return s
}

func (s *Server) launch() {
	s.t.Helper()
	s.cmd = exec.Command(s.bin, "--port", strconv.Itoa(s.port), "--bind", "127.0.0.1", "--dir", s.dir,
		"--save", "", "--appendonly", "no", "--daemonize", "no", "--logfile", filepath.Join(s.dir, "redis.log"))
	if err := s.cmd.Start(); err != nil {
		s.t.Fatalf("start redis-server: %v", err)
	}
	s.done = make(chan struct{})
	go func(cmd *exec.Cmd, done chan struct{}) { _ = cmd.Wait(); close(done) }(s.cmd, s.done)
	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		if c, err := net.DialTimeout("tcp", s.Addr(), 100*time.Millisecond); err == nil {
			_ = c.Close()
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	s.t.Fatalf("redis-server did not become ready on %s", s.Addr())
}

// Addr is host:port.
func (s *Server) Addr() string { return fmt.Sprintf("127.0.0.1:%d", s.port) }

// URL is the redis:// URL for AI_PANEL_REDIS_URL.
func (s *Server) URL() string { return "redis://" + s.Addr() + "/0" }

// Stop kills the process (SIGKILL: simulates a crash). Idempotent.
func (s *Server) Stop() {
	if s.cmd == nil || s.cmd.Process == nil {
		return
	}
	_ = s.cmd.Process.Kill()
	<-s.done
	s.cmd = nil
}

// Restart starts a fresh process on the same port (data is not persisted, like a crashed cache).
func (s *Server) Restart() {
	s.t.Helper()
	s.Stop()
	s.launch()
}
