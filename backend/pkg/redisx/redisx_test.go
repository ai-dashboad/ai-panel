package redisx

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/ai-dashboad/ai-panel/backend/pkg/redisx/redistest"
	"github.com/redis/go-redis/v9"
)

func TestConfigFromEnv(t *testing.T) {
	t.Setenv(EnvURL, "")
	if _, ok := ConfigFromEnv(); ok {
		t.Fatal("unset URL must mean in-memory")
	}
	if c, err := FromEnv(); c != nil || err != nil {
		t.Fatalf("FromEnv without URL must be (nil, nil): %v %v", c, err)
	}
	t.Setenv(EnvURL, " rediss://:s3cret@cache.example.com:6380/2 ")
	cfg, ok := ConfigFromEnv()
	if !ok || cfg.Prefix != "aipanel:" || cfg.FailMode != FailOpen {
		t.Fatalf("%+v", cfg)
	}
	t.Setenv(EnvPrefix, "prod:")
	t.Setenv(EnvFailMode, "CLOSED")
	t.Setenv(EnvTimeout, "750ms")
	cfg, _ = ConfigFromEnv()
	if cfg.Prefix != "prod:" || cfg.FailMode != FailClosed || cfg.Timeout != 750*time.Millisecond {
		t.Fatalf("%+v", cfg)
	}
	if ParseFailMode("nonsense") != FailOpen || ParseFailMode("open") != FailOpen {
		t.Fatal("anything but closed is open")
	}
	c, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	st := c.Status()
	if st.Address != "cache.example.com:6380/2" || !st.TLS || st.Prefix != "prod:" || st.FailMode != FailClosed {
		t.Fatalf("%+v", st)
	}
	if strings.Contains(strings.Join([]string{st.Address, st.LastError}, " "), "s3cret") {
		t.Fatal("status leaks the password")
	}
	if c.Key("rl", "key:1", "w") != "prod:rl:key:1:w" {
		t.Fatal(c.Key("rl", "key:1", "w"))
	}
}

func TestInvalidURLIsAnErrorWithoutSecret(t *testing.T) {
	_, err := New(Config{URL: "http://:hunter2@host:1/0"})
	if err == nil || strings.Contains(err.Error(), "hunter2") {
		t.Fatalf("%v", err)
	}
}

func TestIsConnErr(t *testing.T) {
	if IsConnErr(nil) || IsConnErr(redis.Nil) || IsConnErr(context.Canceled) || IsConnErr(redis.TxFailedErr) {
		t.Fatal("not connection errors")
	}
	if !IsConnErr(errors.New("dial tcp: refused")) || !IsConnErr(context.DeadlineExceeded) {
		t.Fatal("connection errors")
	}
}

func TestCircuitOpensProbesAndRecovers(t *testing.T) {
	srv := redistest.Start(t)
	c, err := New(Config{URL: srv.URL(), Timeout: 300 * time.Millisecond, ProbeInterval: 150 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if err := c.Ping(context.Background()); err != nil || !c.Available() || c.Down() {
		t.Fatalf("healthy: %v", err)
	}
	srv.Stop()
	if err := c.Ping(context.Background()); err == nil {
		t.Fatal("ping must fail")
	}
	if !c.Down() || c.Available() {
		t.Fatal("circuit must be open right after a failure")
	}
	st := c.Status()
	if st.Connected || st.LastError == "" || st.DownSince == nil {
		t.Fatalf("%+v", st)
	}
	time.Sleep(200 * time.Millisecond)
	if !c.Available() { // exactly one caller gets the probe slot
		t.Fatal("a probe must be allowed after ProbeInterval")
	}
	if c.Available() {
		t.Fatal("only one probe per interval")
	}
	srv.Restart()
	deadline := time.Now().Add(5 * time.Second)
	for c.Down() {
		_ = c.Ping(context.Background())
		if time.Now().After(deadline) {
			t.Fatal("did not recover")
		}
		time.Sleep(50 * time.Millisecond)
	}
	if st := c.Status(); !st.Connected || st.LastError != "" || st.Transitions != 2 {
		t.Fatalf("%+v", st)
	}
}
