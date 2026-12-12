// Command updater is the AI Panel upgrade supervisor (see backend/internal/updater and docs/UPGRADE.md).
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/ai-dashboad/ai-panel/backend/internal/updater"
)

var version = "dev"

func main() {
	updater.Version = version
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "version", "--version":
			fmt.Println("ai-panel-updater", version)
			return
		case "status": // docker exec ai-panel-updater ai-panel-updater status
			os.Exit(printStatus())
		}
	}
	cfg, err := updater.FromEnv()
	if err != nil {
		log.Fatalf("updater: configuration: %v", err)
	}
	store, err := updater.OpenStore(cfg.StatePath, cfg.Token)
	if err != nil {
		log.Fatalf("updater: %v", err)
	}
	u := updater.New(cfg, updater.ExecRunner{Dir: cfg.ProjectDir}, store)
	u.Logger = func(format string, args ...any) { log.Printf(format, args...) }

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	go u.RunScheduler(ctx)

	srv := &http.Server{
		Addr:              cfg.Listen,
		Handler:           u.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
	}
	go func() {
		<-ctx.Done()
		sctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(sctx)
	}()
	log.Printf("ai-panel-updater %s listening on %s (project %s, policy %s)", version, cfg.Listen, cfg.ProjectDir, cfg.Policy)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatalf("updater: %v", err)
	}
	// Let an in-flight upgrade finish (compose stop_grace_period is set accordingly) instead of
	// abandoning the gateway half-switched.
	for i := 0; u.Busy() && i < 180; i++ {
		if i == 0 {
			log.Printf("updater stopping: waiting for the running upgrade to finish")
		}
		time.Sleep(time.Second)
	}
}

// printStatus asks the local updater for /v1/status (token from this container's own environment).
func printStatus() int {
	cfg, err := updater.FromEnv()
	if err != nil {
		fmt.Fprintln(os.Stderr, "updater: configuration:", err)
		return 1
	}
	port := cfg.Listen
	if i := strings.LastIndex(port, ":"); i >= 0 {
		port = port[i+1:]
	}
	req, _ := http.NewRequest(http.MethodGet, "http://127.0.0.1:"+port+"/v1/status", nil)
	req.Header.Set("Authorization", "Bearer "+cfg.Token)
	resp, err := (&http.Client{Timeout: 5 * time.Second}).Do(req)
	if err != nil {
		fmt.Fprintln(os.Stderr, "updater not reachable:", err)
		return 1
	}
	defer resp.Body.Close()
	var st updater.Status
	if err := json.NewDecoder(resp.Body).Decode(&st); err != nil || resp.StatusCode != http.StatusOK {
		fmt.Fprintf(os.Stderr, "unexpected answer from the updater (HTTP %d)\n", resp.StatusCode)
		return 1
	}
	ver := func(i *updater.ImageInfo) string {
		if i == nil {
			return "-"
		}
		if i.Version == "" {
			return i.ImageID
		}
		return i.Version
	}
	fmt.Printf("state:    %s\ntrigger:  %s\nfrom:     %s\nto:       %s\n", st.State, st.Trigger, ver(st.From), ver(st.To))
	if st.StartedAt != nil {
		fmt.Printf("started:  %s\n", st.StartedAt.Format(time.RFC3339))
	}
	if st.FinishedAt != nil {
		fmt.Printf("finished: %s\n", st.FinishedAt.Format(time.RFC3339))
	}
	if st.Error != "" {
		fmt.Printf("reason:   %s\n", st.Error)
	}
	if st.Backup != "" {
		fmt.Printf("backup:   backups/%s\n", st.Backup)
	}
	fmt.Printf("policy:   %s (every %ds), backups=%v, health timeout %ds\n", st.Policy, st.IntervalSec, st.Backups, st.HealthTimeout)
	if len(st.ContainerLogs) > 0 {
		fmt.Println("\n-- last output of the failed new container --")
		fmt.Println(strings.Join(st.ContainerLogs, "\n"))
	}
	fmt.Println("\n-- updater log --")
	fmt.Println(strings.Join(st.Logs, "\n"))
	return 0
}
