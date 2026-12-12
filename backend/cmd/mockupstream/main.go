// Command mockupstream runs the fake LLM vendor ("挡板服务") on a port so a
// Provider's baseUrl can point at it. See docs/MOCK_UPSTREAM.md.
package main

import (
	"context"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/ai-dashboad/ai-panel/backend/pkg/mockupstream"
)

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func main() {
	addr := flag.String("addr", envOr("MOCK_UPSTREAM_ADDR", ":9090"), "listen address (env MOCK_UPSTREAM_ADDR)")
	keys := flag.String("keys", envOr("MOCK_UPSTREAM_KEYS", "mock-key"), "comma-separated allowed API keys; empty = accept any non-empty (env MOCK_UPSTREAM_KEYS)")
	delay := flag.Duration("delay", envDuration("MOCK_UPSTREAM_DELAY"), "pause after every streamed event (env MOCK_UPSTREAM_DELAY)")
	slow := flag.Duration("slow", envDuration("MOCK_UPSTREAM_SLOW"), "mock-slow latency, default 2s (env MOCK_UPSTREAM_SLOW)")
	cutAfter := flag.Int("cut-after", envInt("MOCK_UPSTREAM_CUT_AFTER"), "content deltas sent before mock-cut aborts, default 2 (env MOCK_UPSTREAM_CUT_AFTER)")
	retryAfter := flag.String("retry-after", envOr("MOCK_UPSTREAM_RETRY_AFTER", "1"), "Retry-After seconds sent by mock-429")
	mode := flag.String("mode", os.Getenv("MOCK_UPSTREAM_MODE"), "default failure mode when request does not select one (e.g. mock-500)")
	flag.Parse()

	var list []string
	for _, k := range strings.Split(*keys, ",") {
		if k = strings.TrimSpace(k); k != "" {
			list = append(list, k)
		}
	}
	srv := &http.Server{
		Addr: *addr,
		Handler: mockupstream.New(mockupstream.Config{
			APIKeys: list, ChunkDelay: *delay, SlowLatency: *slow, CutAfter: *cutAfter,
			RetryAfter: *retryAfter, DefaultMode: *mode,
		}),
		ReadHeaderTimeout: 10 * time.Second,
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdown)
	}()
	log.Printf("mockupstream listening on %s (keys=%d, delay=%s)", *addr, len(list), *delay)
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
}

func envDuration(k string) time.Duration {
	d, _ := time.ParseDuration(os.Getenv(k))
	return d
}

func envInt(k string) int {
	n, _ := strconv.Atoi(os.Getenv(k))
	return n
}
