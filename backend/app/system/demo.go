package system

import (
	"net/http"

	"github.com/ai-dashboad/ai-panel/backend/pkg/demo"
	"github.com/ai-dashboad/ai-panel/backend/pkg/response"
)

// DemoInfoService exposes the public deployment mode so the SPA can show the
// read-only demo banner / one-click login. The endpoint is unauthenticated and
// carries no secrets.
type DemoInfoService struct{}

// DemoInfo is the GET /api/v1/system/mode payload.
type DemoInfo struct {
	Mode      string `json:"mode"` // "demo" | "production"
	DocsURL   string `json:"docsUrl"`
	GithubURL string `json:"githubUrl"`
	// Demo-only: public read-only login for the one-click "Enter demo" button.
	DemoUsername string `json:"demoUsername,omitempty"`
	DemoPassword string `json:"demoPassword,omitempty"`
}

// NewDemoInfoService returns a ready service.
func NewDemoInfoService() *DemoInfoService { return &DemoInfoService{} }

// Info builds the payload from env (AI_PANEL_MODE, AI_PANEL_DOCS_URL, AI_PANEL_GITHUB_URL).
func (s *DemoInfoService) Info() DemoInfo {
	info := DemoInfo{Mode: demo.Mode(), DocsURL: demo.DocsURL(), GithubURL: demo.GithubURL()}
	if demo.Enabled() {
		info.DemoUsername = demo.Username
		info.DemoPassword = demo.Password
	}
	return info
}

// RegisterRoutes mounts GET /api/v1/system/mode.
func (s *DemoInfoService) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/system/mode", func(w http.ResponseWriter, r *http.Request) {
		response.WriteOK(w, s.Info())
	})
}
