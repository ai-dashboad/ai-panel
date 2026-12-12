// Command migrate manages the AI Panel database schema out of band
// (AI_PANEL_AUTO_MIGRATE=0 deployments, CI, one-off SQLite -> PostgreSQL copies).
// The same commands are available as `gateway migrate ...`. See docs/DATABASE.md.
package main

import (
	"os"

	"github.com/ai-dashboad/ai-panel/backend/internal/migratecli"
)

func main() { os.Exit(migratecli.Run(os.Args[1:], os.Stdout, os.Stderr)) }
