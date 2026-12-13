package main

import (
	"crypto/rand"
	"encoding/base64"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/ai-dashboad/ai-panel/backend/internal/data"
	"github.com/ai-dashboad/ai-panel/backend/internal/migratecli"
)

// Build metadata, injected via -ldflags "-X main.version=... -X main.commit=... -X main.buildDate=...".
var (
	version   = "dev"
	commit    = "none"
	buildDate = ""
)

// runCLI handles non-server subcommands. It returns (exitCode, true) when a
// subcommand was executed, so main() can exit before booting the HTTP server.
func runCLI(args []string, stdout, stderr io.Writer) (int, bool) {
	if len(args) == 0 {
		return 0, false
	}
	switch args[0] {
	case "version", "--version", "-v":
		fmt.Fprintf(stdout, "ai-panel %s (commit %s, built %s)\n", version, commit, buildDate)
		return 0, true
	case "admin-reset-password":
		return cmdResetPassword(args[1:], stdout, stderr), true
	case "migrate":
		return migratecli.Run(args[1:], stdout, stderr), true
	}
	return 0, false
}

// cmdResetPassword: gateway admin-reset-password [--user admin] [--password P | --random]
// The account is also unlocked (failed-login lock lifted); --reset-mfa turns 2FA off. With no flags a random password is generated and printed once. The password can
// also be supplied via AI_PANEL_NEW_PASSWORD to keep it out of the process list.
func cmdResetPassword(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("admin-reset-password", flag.ContinueOnError)
	fs.SetOutput(stderr)
	user := fs.String("user", "admin", "username to reset")
	pw := fs.String("password", "", "new password (min 8 chars); prefer AI_PANEL_NEW_PASSWORD env")
	resetMFA := fs.Bool("reset-mfa", false, "also turn off two-factor authentication (lost authenticator and recovery codes)")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	password := strings.TrimSpace(*pw)
	if password == "" {
		password = strings.TrimSpace(os.Getenv("AI_PANEL_NEW_PASSWORD"))
	}
	generated := false
	if password == "" {
		b := make([]byte, 18)
		if _, err := rand.Read(b); err != nil {
			fmt.Fprintln(stderr, "random:", err)
			return 1
		}
		password = base64.RawURLEncoding.EncodeToString(b)
		generated = true
	}
	db, err := data.Open()
	if err != nil {
		fmt.Fprintln(stderr, "open database:", err)
		return 1
	}
	if err := data.ResetAdminPassword(db, *user, password, *resetMFA); err != nil {
		fmt.Fprintln(stderr, "reset failed:", err)
		return 1
	}
	if generated {
		fmt.Fprintf(stdout, "Password for %q reset. New password (shown once):\n%s\n", *user, password)
	} else {
		fmt.Fprintf(stdout, "Password for %q reset.\n", *user)
	}
	return 0
}
