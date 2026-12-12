package updater

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// Runner executes an external command. The production implementation never involves a shell.
// Run returns stdout; RunCombined returns stdout and stderr interleaved (used for `docker logs`).
type Runner interface {
	Run(ctx context.Context, env []string, name string, args ...string) (string, error)
	RunCombined(ctx context.Context, env []string, name string, args ...string) (string, error)
}

// ExecRunner runs commands with os/exec in Dir. Only an explicit minimal environment (plus the
// caller's extra variables) is passed, so the updater's own secrets never reach child processes.
type ExecRunner struct{ Dir string }

func (r ExecRunner) Run(ctx context.Context, extraEnv []string, name string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = r.Dir
	cmd.Env = append(baseEnv(), extraEnv...)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	err := cmd.Run()
	if err != nil {
		msg := strings.TrimSpace(errb.String())
		if len(msg) > 800 {
			msg = "…" + msg[len(msg)-800:]
		}
		if ctx.Err() != nil {
			return out.String(), fmt.Errorf("%s %s: %w", name, firstArgs(args), ctx.Err())
		}
		return out.String(), fmt.Errorf("%s %s: %v: %s", name, firstArgs(args), err, msg)
	}
	return out.String(), nil
}

func (r ExecRunner) RunCombined(ctx context.Context, extraEnv []string, name string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = r.Dir
	cmd.Env = append(baseEnv(), extraEnv...)
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := cmd.Run(); err != nil {
		return out.String(), fmt.Errorf("%s %s: %v", name, firstArgs(args), err)
	}
	return out.String(), nil
}

func firstArgs(args []string) string {
	n := len(args)
	if n > 2 {
		n = 2
	}
	return strings.Join(args[:n], " ")
}

func baseEnv() []string {
	env := []string{"PATH=" + getenv("PATH", "/usr/local/bin:/usr/bin:/bin"), "HOME=" + getenv("HOME", "/root")}
	for _, k := range []string{"DOCKER_HOST", "DOCKER_CONFIG", "DOCKER_API_VERSION", "DOCKER_CONTEXT", "DOCKER_TLS_VERIFY", "DOCKER_CERT_PATH", "COMPOSE_PROJECT_NAME"} {
		if v := os.Getenv(k); v != "" {
			env = append(env, k+"="+v)
		}
	}
	return env
}

// ContainerInfo is the subset of `docker inspect` the updater needs.
type ContainerInfo struct {
	ID           string
	ImageID      string
	ImageRef     string
	Status       string // running, exited, restarting, ...
	Running      bool
	Restarting   bool
	ExitCode     int
	Health       string // healthy | unhealthy | starting | "" (no healthcheck)
	RestartCount int
	Env          []string
	DataVolume   string // named volume mounted at /data
}

type inspectContainerJSON struct {
	ID    string `json:"Id"`
	Image string `json:"Image"`
	State struct {
		Status     string `json:"Status"`
		Running    bool   `json:"Running"`
		Restarting bool   `json:"Restarting"`
		ExitCode   int    `json:"ExitCode"`
		Health     *struct {
			Status string `json:"Status"`
		} `json:"Health"`
	} `json:"State"`
	RestartCount int `json:"RestartCount"`
	Config       struct {
		Image string   `json:"Image"`
		Env   []string `json:"Env"`
	} `json:"Config"`
	Mounts []struct {
		Type        string `json:"Type"`
		Name        string `json:"Name"`
		Destination string `json:"Destination"`
	} `json:"Mounts"`
}

// ImageDetails is the subset of `docker image inspect` the updater needs.
type ImageDetails struct {
	ID          string
	RepoDigests []string
	Version     string // org.opencontainers.image.version label
}

type inspectImageJSON struct {
	ID          string   `json:"Id"`
	RepoDigests []string `json:"RepoDigests"`
	Config      struct {
		Labels map[string]string `json:"Labels"`
	} `json:"Config"`
}

// Docker wraps the docker CLI calls the upgrade algorithm needs.
type Docker struct {
	R          Runner
	ProjectDir string
	Service    string
}

var errNoSuchObject = errors.New("no such object")

func (d *Docker) docker(ctx context.Context, env []string, args ...string) (string, error) {
	return d.R.Run(ctx, env, "docker", args...)
}

// compose runs `docker compose --project-directory <dir> <args…>`.
func (d *Docker) compose(ctx context.Context, env []string, args ...string) (string, error) {
	full := append([]string{"compose", "--project-directory", d.ProjectDir}, args...)
	return d.R.Run(ctx, env, "docker", full...)
}

// InspectContainer returns errNoSuchObject when the container does not exist.
func (d *Docker) InspectContainer(ctx context.Context, name string) (*ContainerInfo, error) {
	out, err := d.docker(ctx, nil, "inspect", "--type", "container", name)
	if err != nil {
		if strings.Contains(err.Error(), "No such") {
			return nil, errNoSuchObject
		}
		return nil, err
	}
	var arr []inspectContainerJSON
	if err := json.Unmarshal([]byte(out), &arr); err != nil || len(arr) == 0 {
		return nil, fmt.Errorf("unexpected docker inspect output")
	}
	c := arr[0]
	info := &ContainerInfo{
		ID: c.ID, ImageID: c.Image, ImageRef: c.Config.Image,
		Status: c.State.Status, Running: c.State.Running, Restarting: c.State.Restarting,
		ExitCode: c.State.ExitCode, RestartCount: c.RestartCount, Env: c.Config.Env,
	}
	if c.State.Health != nil {
		info.Health = c.State.Health.Status
	}
	for _, m := range c.Mounts {
		if m.Destination == "/data" && m.Type == "volume" {
			info.DataVolume = m.Name
		}
	}
	return info, nil
}

// InspectImage returns errNoSuchObject when the image is not present locally.
func (d *Docker) InspectImage(ctx context.Context, ref string) (*ImageDetails, error) {
	out, err := d.docker(ctx, nil, "image", "inspect", ref)
	if err != nil {
		if strings.Contains(err.Error(), "No such") {
			return nil, errNoSuchObject
		}
		return nil, err
	}
	var arr []inspectImageJSON
	if err := json.Unmarshal([]byte(out), &arr); err != nil || len(arr) == 0 {
		return nil, fmt.Errorf("unexpected docker image inspect output")
	}
	return &ImageDetails{
		ID: arr[0].ID, RepoDigests: arr[0].RepoDigests,
		Version: arr[0].Config.Labels["org.opencontainers.image.version"],
	}, nil
}

// ComposeImage resolves the gateway image reference compose would use (honours .env and an
// optional AI_PANEL_VERSION override).
func (d *Docker) ComposeImage(ctx context.Context, versionOverride string) (string, error) {
	out, err := d.compose(ctx, versionEnv(versionOverride), "config", "--format", "json")
	if err != nil {
		return "", err
	}
	var cfg struct {
		Services map[string]struct {
			Image string `json:"image"`
		} `json:"services"`
	}
	if err := json.Unmarshal([]byte(out), &cfg); err != nil {
		return "", fmt.Errorf("parse compose config: %w", err)
	}
	svc, ok := cfg.Services[d.Service]
	if !ok || svc.Image == "" {
		return "", fmt.Errorf("compose service %q with an image not found in %s", d.Service, d.ProjectDir)
	}
	return svc.Image, nil
}

func versionEnv(v string) []string {
	if v == "" {
		return nil
	}
	return []string{"AI_PANEL_VERSION=" + v}
}

// Digest picks the first repo digest ("repo@sha256:…" → "sha256:…").
func (i *ImageDetails) Digest() string {
	for _, rd := range i.RepoDigests {
		if _, after, ok := strings.Cut(rd, "@"); ok {
			return after
		}
	}
	return ""
}

// repoOf strips the tag from an image reference ("host:5000/ns/img:tag" → "host:5000/ns/img").
// ok is false for digest references, which cannot carry a rollback tag.
func repoOf(ref string) (string, bool) {
	if strings.Contains(ref, "@") {
		return "", false
	}
	slash := strings.LastIndex(ref, "/")
	if colon := strings.LastIndex(ref, ":"); colon > slash {
		return ref[:colon], true
	}
	return ref, true
}
