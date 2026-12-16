#!/usr/bin/env bash
# AI Panel — one-click VPS installer.
#
#   curl -fsSL https://docs.ai.dtok.io/install.sh | bash
#   curl -fsSL https://docs.ai.dtok.io/install.sh | bash -s -- --domain example.com --email me@x.com
#   bash install.sh --domain example.com --email me@x.com --dir /opt/ai-panel --channel stable
#   bash install.sh --offline            # from an unpacked offline bundle (no internet needed), see docs/DEPLOY.md
#
# Idempotent: re-running upgrades / reconfigures and never touches an existing .env secret or the data volume.
# See docs/DEPLOY.md and docs/UPGRADE.md.
set -eu

INSTALLER_VERSION="1"
DEFAULT_IMAGE="ghcr.io/ai-dashboad/ai-panel"
DEFAULT_DIR="/opt/ai-panel"
CLI_PATH="${AI_PANEL_CLI_PATH:-/usr/local/bin/ai-panel}"
GATEWAY_CONTAINER="ai-panel-gateway"

# ---------------------------------------------------------------- output ---
if [ -t 1 ]; then
  C_RED=$'\033[0;31m'; C_GRN=$'\033[0;32m'; C_YEL=$'\033[1;33m'; C_BLD=$'\033[1m'; C_OFF=$'\033[0m'
else
  C_RED=""; C_GRN=""; C_YEL=""; C_BLD=""; C_OFF=""
fi
info() { printf '%s==>%s %s\n' "$C_GRN" "$C_OFF" "$*"; }
warn() { printf '%sWARN:%s %s\n' "$C_YEL" "$C_OFF" "$*" >&2; }
die()  { printf '%sERROR:%s %s\n' "$C_RED" "$C_OFF" "$*" >&2; exit 1; }

usage() {
  cat <<'EOF'
AI Panel installer

Usage: install.sh [options]

  --domain <host>       Public domain; enables automatic HTTPS (Caddy + Let's Encrypt).
                        DNS A/AAAA must already point at this server; ports 80/443 must be open.
  --email <addr>        ACME contact email (recommended with --domain).
  --dir <path>          Install directory (default /opt/ai-panel; ~/ai-panel on macOS).
  --channel <c>         latest (default): follow the newest release (image tag "latest").
                        stable: stay on the current X.Y release line (patch updates only).
  --version <tag>       Pin an exact image tag (e.g. v0.2.0). Overrides --channel.
  --port <n>            HTTP port when no --domain is given (default 80). Ignored with --domain.
  --no-updater          Do not install the AI Panel updater (no automatic / console upgrades).
                        (--no-watchtower is accepted as an alias; Watchtower is no longer used.)
  --image <repo>        Override image repository (default ghcr.io/ai-dashboad/ai-panel).
  --no-docker-install   Fail instead of installing Docker when it is missing.
  --offline             Intranet / air-gapped install: never contact the internet (no image pull, no GitHub
                        lookup, no Docker download, no automatic updates). Images come from an offline bundle
                        built by scripts/make-offline-bundle.sh (or downloaded from the GitHub release).
                        Run this script from the unpacked bundle, or add --bundle. Re-running with a newer
                        bundle upgrades (data is backed up first). Docker must already be installed.
  --online              Switch an offline install back to normal (registry pulls, auto-upgrade).
  --bundle <path>       Offline bundle (ai-panel-offline-*.tar.gz or its unpacked directory).
  --cert <file> --key <file>
                        Serve HTTPS with your own certificate (needs --domain). Required for HTTPS offline,
                        where Let's Encrypt is unreachable. Re-run with new files to rotate.
  --dry-run             Print what would be done; change nothing.
  --uninstall           Stop and remove containers + helper CLI. Keeps data unless --purge.
  --purge               With --uninstall: also delete volumes (database!) and the install dir.
  -y, --yes             Do not ask for confirmation (needed with --purge when not on a TTY).
  -h, --help            This help.
EOF
}

# ------------------------------------------------------------- defaults ----
DOMAIN=""; EMAIL=""; INSTALL_DIR=""; CHANNEL=""; PIN_VERSION=""; HTTP_PORT=""
UPDATER=""; UPDATER_IMAGE=""; IMAGE=""; DOCKER_INSTALL=1; DRY_RUN=0; UNINSTALL=0; PURGE=0; ASSUME_YES=0
OS_KIND=""; OS_ID=""; ARCH=""; SUDO=""
JWT_SECRET=""; SECRET_KEY=""; PUBLIC_URL=""; ADMIN_PASSWORD=""; UPD_TOKEN=""; ADMIN_PASSWORD_NEW=0; MIGRATING_WATCHTOWER=0
AI_PANEL_VERSION_TAG=""
UPDATE_INTERVAL=""; UPDATE_CHECK=""; DEMO_SEED=""; DEMO_CHAT=""
OFFLINE=""; BUNDLE=""; BUNDLE_DIR=""; BUNDLE_TMP=""; PREV_TAG=""
TLS_CERT_SRC=""; TLS_KEY_SRC=""; TLS_CUSTOM=0; TLS_UPDATED=0

parse_args() {
  while [ $# -gt 0 ]; do
    case "$1" in
      --domain)   [ $# -ge 2 ] || die "--domain needs a value"; DOMAIN="$2"; shift 2 ;;
      --domain=*) DOMAIN="${1#*=}"; shift ;;
      --email)    [ $# -ge 2 ] || die "--email needs a value"; EMAIL="$2"; shift 2 ;;
      --email=*)  EMAIL="${1#*=}"; shift ;;
      --dir)      [ $# -ge 2 ] || die "--dir needs a value"; INSTALL_DIR="$2"; shift 2 ;;
      --dir=*)    INSTALL_DIR="${1#*=}"; shift ;;
      --channel)  [ $# -ge 2 ] || die "--channel needs a value"; CHANNEL="$2"; shift 2 ;;
      --channel=*) CHANNEL="${1#*=}"; shift ;;
      --version)  [ $# -ge 2 ] || die "--version needs a value"; PIN_VERSION="$2"; shift 2 ;;
      --version=*) PIN_VERSION="${1#*=}"; shift ;;
      --port)     [ $# -ge 2 ] || die "--port needs a value"; HTTP_PORT="$2"; shift 2 ;;
      --port=*)   HTTP_PORT="${1#*=}"; shift ;;
      --image)    [ $# -ge 2 ] || die "--image needs a value"; IMAGE="$2"; shift 2 ;;
      --image=*)  IMAGE="${1#*=}"; shift ;;
      --no-updater|--no-watchtower) UPDATER=0; shift ;;
      --updater|--watchtower)       UPDATER=1; shift ;;
      --no-docker-install) DOCKER_INSTALL=0; shift ;;
      --offline)  OFFLINE=1; shift ;;
      --online)   OFFLINE=0; shift ;;
      --bundle)   [ $# -ge 2 ] || die "--bundle needs a value"; BUNDLE="$2"; OFFLINE=1; shift 2 ;;
      --bundle=*) BUNDLE="${1#*=}"; OFFLINE=1; shift ;;
      --cert)     [ $# -ge 2 ] || die "--cert needs a value"; TLS_CERT_SRC="$2"; shift 2 ;;
      --cert=*)   TLS_CERT_SRC="${1#*=}"; shift ;;
      --key)      [ $# -ge 2 ] || die "--key needs a value"; TLS_KEY_SRC="$2"; shift 2 ;;
      --key=*)    TLS_KEY_SRC="${1#*=}"; shift ;;
      --dry-run)  DRY_RUN=1; shift ;;
      --uninstall) UNINSTALL=1; shift ;;
      --purge)    PURGE=1; shift ;;
      -y|--yes)   ASSUME_YES=1; shift ;;
      -h|--help)  usage; exit 0 ;;
      *) usage >&2; die "unknown option: $1" ;;
    esac
  done
}

# ------------------------------------------------------------- helpers -----
# Run a command (privileged when needed); in dry-run only print it.
run() {
  if [ "$DRY_RUN" = 1 ]; then
    printf '  [dry-run] %s\n' "$*"
    return 0
  fi
  "$@"
}
as_root() {
  if [ -n "$SUDO" ]; then "$SUDO" "$@"; else "$@"; fi
}
run_root() {
  if [ "$DRY_RUN" = 1 ]; then
    printf '  [dry-run] %s%s\n' "${SUDO:+$SUDO }" "$*"
    return 0
  fi
  as_root "$@"
}
have() { command -v "$1" >/dev/null 2>&1; }

rand_alnum() { # rand_alnum <len>
  local n=$1 out=""
  if have openssl; then
    out=$(openssl rand -base64 $((n * 3)) 2>/dev/null | LC_ALL=C tr -dc 'A-Za-z0-9' | cut -c1-"$n" || true)
  fi
  if [ "${#out}" -lt "$n" ]; then
    out=$(LC_ALL=C tr -dc 'A-Za-z0-9' </dev/urandom 2>/dev/null | dd bs=1 count="$n" 2>/dev/null || true)
  fi
  [ "${#out}" -ge "$n" ] || die "could not generate random secret"
  printf '%s' "$out"
}

valid_domain() { printf '%s' "$1" | grep -Eq '^([A-Za-z0-9]([A-Za-z0-9-]{0,61}[A-Za-z0-9])?\.)+[A-Za-z]{2,}$'; }
valid_email()  { printf '%s' "$1" | grep -Eq '^[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}$'; }
valid_dir()    { printf '%s' "$1" | grep -Eq '^/[A-Za-z0-9._/-]+$'; }
valid_tag()    { printf '%s' "$1" | grep -Eq '^[A-Za-z0-9_][A-Za-z0-9._-]{0,127}$'; }
valid_image()  { printf '%s' "$1" | grep -Eq '^[a-z0-9][a-z0-9._/:-]*$'; }
valid_port()   { printf '%s' "$1" | grep -Eq '^[0-9]{1,5}$' && [ "$1" -ge 1 ] && [ "$1" -le 65535 ]; }

# ------------------------------------------------------------ detection ----
detect_platform() {
  case "$(uname -s)" in
    Linux)  OS_KIND=linux ;;
    Darwin) OS_KIND=macos ;;
    *) die "unsupported OS: $(uname -s) (Linux is supported; macOS only for local evaluation)" ;;
  esac
  case "$(uname -m)" in
    x86_64|amd64) ARCH=amd64 ;;
    aarch64|arm64) ARCH=arm64 ;;
    *) die "unsupported CPU architecture: $(uname -m) (images are built for amd64 and arm64)" ;;
  esac
  if [ "$OS_KIND" = linux ] && [ -r /etc/os-release ]; then
    # shellcheck disable=SC1091
    OS_ID=$(. /etc/os-release && printf '%s' "${ID:-linux}")
  fi
  if [ "$OS_KIND" = macos ]; then
    warn "macOS detected: this installer targets Linux VPS hosts. Continuing for local evaluation only (Docker Desktop must be running)."
    OS_ID=macos
  fi
  info "Platform: ${OS_ID:-$OS_KIND}/$ARCH"
}

setup_privileges() {
  if [ "$OS_KIND" = macos ]; then SUDO=""; return 0; fi
  if [ "$(id -u)" -eq 0 ]; then SUDO=""; return 0; fi
  # Used by deploy/test-install.sh so a fake `docker` on PATH is not bypassed by sudo's secure_path.
  if [ "${AI_PANEL_INSTALL_NO_SUDO:-0}" = 1 ]; then SUDO=""; return 0; fi
  if have sudo; then
    SUDO="sudo"
    if [ "$DRY_RUN" = 0 ]; then
      info "Not running as root; using sudo (you may be prompted for your password)"
      sudo -v || die "sudo authentication failed"
    fi
  elif [ "$DRY_RUN" = 1 ]; then
    warn "not root and sudo is missing (ignored in dry-run)"
  else
    die "this installer must run as root or with sudo available"
  fi
}

install_docker() {
  if have docker && as_root docker compose version >/dev/null 2>&1; then
    info "$(as_root docker --version 2>/dev/null | cut -d, -f1) + compose plugin found"
    return 0
  fi
  [ "$DOCKER_INSTALL" = 1 ] || die "Docker with the compose plugin is required (--no-docker-install given)"
  [ "$OFFLINE" != 1 ] || die "Docker Engine with the compose plugin is required and --offline never downloads it. Install it from your own package mirror (docker-ce + docker-compose-plugin, or your distribution's docker + docker compose v2) and re-run."
  [ "$OS_KIND" = linux ] || die "Docker Desktop with compose is required on macOS; install it and re-run."
  info "Installing Docker Engine + compose plugin"
  case "$OS_ID" in
    alpine)
      run_root apk add --no-cache docker docker-cli-compose curl
      run_root rc-update add docker boot
      run_root service docker start
      ;;
    *)
      have curl || die "curl is required to install Docker"
      if [ "$DRY_RUN" = 1 ]; then
        printf '  [dry-run] curl -fsSL https://get.docker.com | %ssh\n' "${SUDO:+$SUDO }"
      else
        tmp=$(mktemp)
        curl -fsSL https://get.docker.com -o "$tmp" || die "could not download https://get.docker.com"
        as_root sh "$tmp" || { rm -f "$tmp"; die "Docker installation failed (see output above)"; }
        rm -f "$tmp"
      fi
      if have systemctl; then
        run_root systemctl enable --now docker
      fi
      ;;
  esac
  if [ "$DRY_RUN" = 0 ]; then
    as_root docker compose version >/dev/null 2>&1 || die "docker compose plugin still missing after install"
  fi
}

port_in_use() { # port_in_use <port>
  if have ss; then ss -ltnH 2>/dev/null | awk '{print $4}' | grep -Eq "[:.]$1\$"
  elif have lsof; then lsof -iTCP:"$1" -sTCP:LISTEN >/dev/null 2>&1
  else return 1
  fi
}

# --------------------------------------------------------- configuration ---
INSTALL_DIR_SET=0
ENV_FILE=""; COMPOSE_FILE=""; CADDY_FILE=""

env_get() { # env_get KEY  (reads existing .env without sourcing it)
  [ -n "$ENV_FILE" ] && [ -f "$ENV_FILE" ] || return 0
  as_root cat "$ENV_FILE" 2>/dev/null | sed -n "s/^$1=//p" | tail -n 1
}

resolve_install_dir() {
  if [ -z "$INSTALL_DIR" ]; then
    if [ "$OS_KIND" = macos ]; then INSTALL_DIR="$HOME/ai-panel"; else INSTALL_DIR="$DEFAULT_DIR"; fi
  fi
  valid_dir "$INSTALL_DIR" || die "invalid --dir '$INSTALL_DIR' (use an absolute path of letters, digits, . _ - /)"
  INSTALL_DIR_SET=1
  ENV_FILE="$INSTALL_DIR/.env"; COMPOSE_FILE="$INSTALL_DIR/docker-compose.yml"; CADDY_FILE="$INSTALL_DIR/Caddyfile"
}

# Merge: CLI flags > existing .env > defaults.
resolve_config() {
  [ "$INSTALL_DIR_SET" = 1 ] || resolve_install_dir
  local chan_flag=$CHANNEL
  [ -n "$DOMAIN" ]    || DOMAIN=$(env_get AI_PANEL_DOMAIN)
  [ -n "$EMAIL" ]     || EMAIL=$(env_get AI_PANEL_ACME_EMAIL)
  [ -n "$HTTP_PORT" ] || HTTP_PORT=$(env_get AI_PANEL_HTTP_PORT)
  [ -n "$HTTP_PORT" ] || HTTP_PORT=80
  [ -n "$UPDATER" ] || UPDATER=$(env_get AI_PANEL_UPDATER)
  [ -n "$UPDATER" ] || UPDATER=$(env_get AI_PANEL_WATCHTOWER)   # installs created before the updater (Watchtower era)
  [ -n "$UPDATER" ] || UPDATER=1
  if [ "$OFFLINE" = 1 ]; then
    # the updater pulls from a registry and checks GitHub; neither exists here
    UPDATER=0
  fi
  local image_flag=$IMAGE
  [ -n "$IMAGE" ]     || IMAGE=$(env_get AI_PANEL_IMAGE)
  [ -n "$IMAGE" ]     || IMAGE="${AI_PANEL_IMAGE:-$DEFAULT_IMAGE}"
  # updater image: AI_PANEL_UPDATER_IMAGE env > .env (unless --image was given) > "<gateway image>-updater"
  UPDATER_IMAGE="${AI_PANEL_UPDATER_IMAGE:-}"
  if [ -z "$UPDATER_IMAGE" ] && [ -z "$image_flag" ]; then UPDATER_IMAGE=$(env_get AI_PANEL_UPDATER_IMAGE); fi
  [ -n "$UPDATER_IMAGE" ] || UPDATER_IMAGE="${IMAGE}-updater"
  local prev_channel; prev_channel=$(env_get AI_PANEL_CHANNEL)
  [ -n "$CHANNEL" ]   || CHANNEL="$prev_channel"
  [ -n "$CHANNEL" ]   || CHANNEL=latest
  UPDATE_INTERVAL=$(env_get AI_PANEL_UPDATE_INTERVAL); [ -n "$UPDATE_INTERVAL" ] || UPDATE_INTERVAL=21600
  UPDATE_CHECK=$(env_get AI_PANEL_UPDATE_CHECK);       [ -n "$UPDATE_CHECK" ]    || UPDATE_CHECK=1
  if [ "$OFFLINE" = 1 ]; then UPDATE_CHECK=0; fi
  DEMO_SEED=$(env_get AI_PANEL_DEMO_SEED);             [ -n "$DEMO_SEED" ]       || DEMO_SEED=0
  DEMO_CHAT=$(env_get AI_PANEL_DEMO_CHAT);             [ -n "$DEMO_CHAT" ]       || DEMO_CHAT=0
  printf '%s' "$UPDATE_INTERVAL" | grep -Eq '^[0-9]+$' || die "AI_PANEL_UPDATE_INTERVAL must be seconds"

  if [ -n "$DOMAIN" ]; then valid_domain "$DOMAIN" || die "invalid --domain '$DOMAIN'"; fi
  if [ -n "$EMAIL" ];  then valid_email "$EMAIL"   || die "invalid --email '$EMAIL'"; fi
  valid_port "$HTTP_PORT" || die "invalid --port '$HTTP_PORT'"
  valid_image "$IMAGE" || die "invalid --image '$IMAGE'"
  valid_image "$UPDATER_IMAGE" || die "invalid AI_PANEL_UPDATER_IMAGE '$UPDATER_IMAGE'"
  case "$CHANNEL" in latest|stable) ;; *) die "--channel must be 'latest' or 'stable'" ;; esac
  case "$UPDATER" in 0|1) ;; *) die "internal: bad updater flag" ;; esac
  if [ -n "$DOMAIN" ] && [ "$HTTP_PORT" != 80 ]; then
    warn "--port is ignored when --domain is set (HTTPS needs 80/443)"
    HTTP_PORT=80
  fi
  [ -z "$PIN_VERSION" ] || valid_tag "$PIN_VERSION" || die "invalid --version '$PIN_VERSION'"

  # HTTPS with the operator's own certificate
  if [ -n "$TLS_CERT_SRC$TLS_KEY_SRC" ]; then
    [ -n "$TLS_CERT_SRC" ] && [ -n "$TLS_KEY_SRC" ] || die "--cert and --key must be given together"
    [ -n "$DOMAIN" ] || die "--cert/--key need --domain (the host name the certificate was issued for)"
    [ -r "$TLS_CERT_SRC" ] || die "cannot read --cert '$TLS_CERT_SRC'"
    [ -r "$TLS_KEY_SRC" ] || die "cannot read --key '$TLS_KEY_SRC'"
    if have openssl; then openssl x509 -noout -in "$TLS_CERT_SRC" >/dev/null 2>&1 || die "--cert is not a PEM certificate"; fi
    TLS_CUSTOM=1
  elif [ -n "$DOMAIN" ] && as_root test -f "$INSTALL_DIR/certs/server.crt" 2>/dev/null; then
    TLS_CUSTOM=1   # keep serving the certificate installed earlier
  fi
  if [ "$OFFLINE" = 1 ] && [ -n "$DOMAIN" ] && [ "$TLS_CUSTOM" != 1 ]; then
    die "--offline with --domain needs your own certificate (--cert <file> --key <file>): Let's Encrypt cannot reach this server. Or omit --domain for plain HTTP / terminate TLS on your own proxy."
  fi

  # Image tag
  local prev_tag; prev_tag=$(env_get AI_PANEL_VERSION)
  PREV_TAG=$prev_tag
  if [ -n "$PIN_VERSION" ]; then
    AI_PANEL_VERSION_TAG="$PIN_VERSION"
  elif [ "$OFFLINE" = 1 ]; then
    [ -n "$prev_tag" ] || die "offline install without a bundle: run install.sh from the unpacked offline bundle or pass --bundle <file>"
    AI_PANEL_VERSION_TAG="$prev_tag"
  elif [ -n "${AI_PANEL_VERSION:-}" ]; then
    valid_tag "$AI_PANEL_VERSION" || die "invalid AI_PANEL_VERSION '$AI_PANEL_VERSION'"
    AI_PANEL_VERSION_TAG="$AI_PANEL_VERSION"
  elif [ "$CHANNEL" = stable ]; then
    if [ -n "$chan_flag" ]; then AI_PANEL_VERSION_TAG=$(resolve_stable_tag ""); else AI_PANEL_VERSION_TAG=$(resolve_stable_tag "$prev_tag"); fi
  elif [ -z "$chan_flag" ] && [ "$prev_channel" = "$CHANNEL" ] && [ -n "$prev_tag" ]; then
    AI_PANEL_VERSION_TAG="$prev_tag"
  else
    AI_PANEL_VERSION_TAG=latest
  fi

  # Secrets: keep existing, otherwise generate.
  JWT_SECRET=$(env_get JWT_SECRET)
  if [ -z "$JWT_SECRET" ]; then JWT_SECRET=$(rand_alnum 64); fi
  SECRET_KEY=$(env_get AI_PANEL_SECRET_KEY)
  if [ -z "$SECRET_KEY" ]; then SECRET_KEY=$(rand_alnum 64); fi
  ADMIN_PASSWORD=$(env_get AI_PANEL_ADMIN_PASSWORD)
  if [ -z "$ADMIN_PASSWORD" ] && [ -z "$(env_get JWT_SECRET)" ]; then
    # fresh install: first boot seeds the admin account with this password
    ADMIN_PASSWORD=$(rand_alnum 20); ADMIN_PASSWORD_NEW=1
  fi
  # Bearer token for the updater API. Installs that used Watchtower keep their token (WATCHTOWER_HTTP_API_TOKEN).
  UPD_TOKEN=$(env_get AI_PANEL_UPDATER_TOKEN)
  if [ -z "$UPD_TOKEN" ]; then UPD_TOKEN=$(env_get WATCHTOWER_HTTP_API_TOKEN); fi
  if [ -z "$UPD_TOKEN" ]; then UPD_TOKEN=$(rand_alnum 40); fi
  # Public URL from domain when not already set (console system settings can override later).
  PUBLIC_URL=$(env_get AI_PANEL_PUBLIC_URL)
  if [ -z "$PUBLIC_URL" ] && [ -n "$DOMAIN" ]; then PUBLIC_URL="https://${DOMAIN}"; fi
  # An existing Watchtower-era install is migrated: the new compose file drops watchtower and `up --remove-orphans` removes it.
  MIGRATING_WATCHTOWER=0
  if [ -f "$COMPOSE_FILE" ] && as_root grep -q '^  watchtower:' "$COMPOSE_FILE" 2>/dev/null; then MIGRATING_WATCHTOWER=1; fi
}

# stable channel = pin to the current MAJOR.MINOR line so the updater only applies patch releases.
resolve_stable_tag() { # resolve_stable_tag <previous tag>
  local prev=$1 repo json tag
  if printf '%s' "$prev" | grep -Eq '^[0-9]+\.[0-9]+$' && [ "$(env_get AI_PANEL_CHANNEL)" = stable ]; then
    printf '%s' "$prev"; return 0
  fi
  repo="${AI_PANEL_UPDATE_REPO:-ai-dashboad/ai-panel}"
  if have curl; then
    json=$(curl -fsSL -m 10 "https://api.github.com/repos/$repo/releases/latest" 2>/dev/null || true)
    tag=$(printf '%s' "$json" | sed -n 's/.*"tag_name"[[:space:]]*:[[:space:]]*"v\{0,1\}\([0-9]*\.[0-9]*\)\.[0-9][^"]*".*/\1/p' | head -n 1)
    if [ -n "$tag" ]; then printf '%s' "$tag"; return 0; fi
  fi
  warn "could not resolve a stable release line from GitHub (no release yet?); falling back to image tag 'latest'"
  printf 'latest'
}

# ------------------------------------------------------------ generators ---
gen_env() {
  cat <<EOF
# Generated by AI Panel install.sh (v${INSTALLER_VERSION}). Safe to edit; re-run install.sh or \`ai-panel upgrade\` to apply.
# Keep this file private (chmod 600): it contains secrets.

# --- image / channel ---
AI_PANEL_IMAGE=${IMAGE}
AI_PANEL_VERSION=${AI_PANEL_VERSION_TAG}
AI_PANEL_CHANNEL=${CHANNEL}
$(if [ "$OFFLINE" = 1 ]; then printf '# Offline install: no registry / GitHub access. Upgrade with: sudo bash <new bundle>/install.sh --offline\nAI_PANEL_OFFLINE=1\n'; fi)

# --- public endpoint ---
AI_PANEL_DOMAIN=${DOMAIN}
AI_PANEL_ACME_EMAIL=${EMAIL}
AI_PANEL_HTTP_PORT=${HTTP_PORT}

# --- secrets ---
JWT_SECRET=${JWT_SECRET}
# Dedicated key material for encrypting secrets at rest (payment, SMTP, TOTP…). Keep stable; do not rotate with JWT.
AI_PANEL_SECRET_KEY=${SECRET_KEY}
EOF
  if [ -n "$PUBLIC_URL" ]; then
    cat <<EOF
# External origin (password-reset links, Passkeys, OAuth, webhooks). Console System settings can override.
AI_PANEL_PUBLIC_URL=${PUBLIC_URL}
EOF
  fi
  if [ -n "$ADMIN_PASSWORD" ]; then
    cat <<EOF
# First-boot admin password. Only read when the database is empty; install.sh removes this line
# after the first successful start. Change it later with: ai-panel passwd
AI_PANEL_ADMIN_PASSWORD=${ADMIN_PASSWORD}
EOF
  fi
  cat <<EOF

# --- production defaults (never enable demo data on a real install) ---
AI_PANEL_DEMO_SEED=${DEMO_SEED}
AI_PANEL_DEMO_CHAT=${DEMO_CHAT}
AI_PANEL_UPDATE_CHECK=${UPDATE_CHECK}

# --- automatic upgrades (AI Panel updater: health-gated, rolls back a bad version); interval in seconds ---
# Optional knobs (add to this file to change): AI_PANEL_UPDATE_POLICY=auto|off  AI_PANEL_UPDATE_BACKUP=1|0
#   AI_PANEL_UPDATE_HEALTH_TIMEOUT=120  AI_PANEL_UPDATE_STABLE_SECONDS=15
AI_PANEL_UPDATER=${UPDATER}
AI_PANEL_UPDATER_IMAGE=${UPDATER_IMAGE}
AI_PANEL_INSTALL_DIR=${INSTALL_DIR}
AI_PANEL_UPDATE_INTERVAL=${UPDATE_INTERVAL}
EOF
  if [ "$UPDATER" = 1 ]; then
    cat <<EOF
AI_PANEL_UPDATER_TOKEN=${UPD_TOKEN}
AI_PANEL_UPDATER_URL=http://updater:8080
EOF
  fi
  # carry over any keys the installer does not manage (custom settings survive re-runs)
  local extra=""
  if [ -f "$ENV_FILE" ]; then
    extra=$(as_root cat "$ENV_FILE" 2>/dev/null | grep -E '^[A-Za-z_][A-Za-z0-9_]*=' \
      | grep -Ev '^(AI_PANEL_IMAGE|AI_PANEL_VERSION|AI_PANEL_CHANNEL|AI_PANEL_OFFLINE|AI_PANEL_DOMAIN|AI_PANEL_ACME_EMAIL|AI_PANEL_HTTP_PORT|JWT_SECRET|AI_PANEL_SECRET_KEY|AI_PANEL_PUBLIC_URL|AI_PANEL_ADMIN_PASSWORD|AI_PANEL_DEMO_SEED|AI_PANEL_DEMO_CHAT|AI_PANEL_UPDATE_CHECK|AI_PANEL_WATCHTOWER|AI_PANEL_UPDATER|AI_PANEL_UPDATER_IMAGE|AI_PANEL_UPDATER_TOKEN|AI_PANEL_UPDATER_URL|AI_PANEL_INSTALL_DIR|AI_PANEL_UPDATE_INTERVAL|WATCHTOWER_HTTP_API_TOKEN|WATCHTOWER_HTTP_API_URL)=' || true)
  fi
  if [ -n "$extra" ]; then
    printf '\n# --- custom (preserved from previous .env) ---\n%s\n' "$extra"
  fi
}

gen_caddyfile() {
  if [ -n "$DOMAIN" ]; then
    printf '{\n'
    if [ -n "$EMAIL" ]; then printf '\temail %s\n' "$EMAIL"; fi
    printf '}\n\n'
    printf '%s {\n' "$DOMAIN"
  else
    printf '{\n\tauto_https off\n}\n\n'
    printf ':80 {\n'
  fi
  if [ -n "$DOMAIN" ] && [ "$TLS_CUSTOM" = 1 ]; then
    printf '\t# certificate supplied by the operator (install.sh --cert/--key); no ACME\n'
    printf '\ttls /certs/server.crt /certs/server.key\n\n'
  fi
  cat <<'EOF'
	# flush_interval -1: stream SSE / chat completions without buffering
	reverse_proxy gateway:8080 {
		flush_interval -1
	}
}
EOF
}

gen_compose() {
  cat <<'EOF'
# Generated by AI Panel install.sh. Edits are overwritten on re-run — put customisations in
# docker-compose.override.yml (merged automatically). Reference copy: deploy/docker-compose.install.yml
name: ai-panel

services:
  gateway:
    image: ${AI_PANEL_IMAGE:-ghcr.io/ai-dashboad/ai-panel}:${AI_PANEL_VERSION:-latest}
    container_name: ai-panel-gateway
    restart: unless-stopped
    environment:
      HTTP_ADDR: ":8080"
      JWT_SECRET: ${JWT_SECRET:?JWT_SECRET missing from .env}
      AI_PANEL_ADMIN_PASSWORD: ${AI_PANEL_ADMIN_PASSWORD:-}
      AI_PANEL_DEMO_SEED: ${AI_PANEL_DEMO_SEED:-0}
      AI_PANEL_DEMO_CHAT: ${AI_PANEL_DEMO_CHAT:-0}
      AI_PANEL_UPDATE_CHECK: ${AI_PANEL_UPDATE_CHECK:-1}
      AI_PANEL_UPDATE_REPO: ${AI_PANEL_UPDATE_REPO:-ai-dashboad/ai-panel}
      AI_PANEL_UPDATER_URL: ${AI_PANEL_UPDATER_URL:-}
      AI_PANEL_UPDATER_TOKEN: ${AI_PANEL_UPDATER_TOKEN:-}
    volumes:
      - gateway_data:/data
    healthcheck:
      test: ["CMD", "wget", "-qO-", "http://127.0.0.1:8080/healthz"]
      interval: 15s
      timeout: 5s
      retries: 5
      start_period: 20s
    # time for in-flight streaming responses to finish when the container is replaced (SIGTERM → drain → exit)
    stop_grace_period: 45s
    networks:
      - edge
EOF
  if [ "$UPDATER" = 1 ]; then
    printf '      - wtapi\n'
  fi
  cat <<'EOF'

  caddy:
    image: caddy:2-alpine
    container_name: ai-panel-caddy
    restart: unless-stopped
    depends_on:
      gateway:
        condition: service_healthy
EOF
  if [ -n "$DOMAIN" ]; then
    cat <<'EOF'
    ports:
      - "80:80"
      - "443:443"
      - "443:443/udp"
EOF
  else
    cat <<'EOF'
    ports:
      - "${AI_PANEL_HTTP_PORT:-80}:80"
EOF
  fi
  cat <<'EOF'
    volumes:
      - ./Caddyfile:/etc/caddy/Caddyfile:ro
      - caddy_data:/data
      - caddy_config:/config
EOF
  if [ -n "$DOMAIN" ] && [ "$TLS_CUSTOM" = 1 ]; then
    printf '      - ./certs:/certs:ro\n'
  fi
  cat <<'EOF'
    networks:
      - edge
EOF
  if [ "$UPDATER" = 1 ]; then
    cat <<'EOF'

  # Upgrades with a health gate and automatic rollback (docs/UPGRADE.md). It recreates ONLY the gateway
  # via `docker compose`, so it needs the docker socket and this directory at the same path as on the host.
  # Its HTTP API (console "Upgrade now" button) lives on the internal-only `wtapi` network that is shared
  # with the gateway and nothing else; it is never published to the host.
  updater:
    image: ${AI_PANEL_UPDATER_IMAGE:-ghcr.io/ai-dashboad/ai-panel-updater}:${AI_PANEL_UPDATER_TAG:-latest}
    container_name: ai-panel-updater
    restart: unless-stopped
    stop_grace_period: 190s
    environment:
      AI_PANEL_UPDATER_TOKEN: ${AI_PANEL_UPDATER_TOKEN:?AI_PANEL_UPDATER_TOKEN missing from .env}
      AI_PANEL_UPDATER_PROJECT_DIR: ${AI_PANEL_INSTALL_DIR:?AI_PANEL_INSTALL_DIR missing from .env}
      AI_PANEL_UPDATE_INTERVAL: ${AI_PANEL_UPDATE_INTERVAL:-21600}
      AI_PANEL_UPDATE_POLICY: ${AI_PANEL_UPDATE_POLICY:-auto}
      AI_PANEL_UPDATE_BACKUP: ${AI_PANEL_UPDATE_BACKUP:-1}
      AI_PANEL_UPDATE_HEALTH_TIMEOUT: ${AI_PANEL_UPDATE_HEALTH_TIMEOUT:-120}
      AI_PANEL_UPDATE_STABLE_SECONDS: ${AI_PANEL_UPDATE_STABLE_SECONDS:-15}
    volumes:
      - /var/run/docker.sock:/var/run/docker.sock
      - ${AI_PANEL_INSTALL_DIR}:${AI_PANEL_INSTALL_DIR}
      - updater_data:/state
    networks:
      - wtapi
EOF
  fi
  cat <<'EOF'

volumes:
  gateway_data:
  caddy_data:
  caddy_config:
EOF
  if [ "$UPDATER" = 1 ]; then
    printf '  updater_data:\n'
  fi
  cat <<'EOF'

networks:
  edge: {}
EOF
  if [ "$UPDATER" = 1 ]; then
    cat <<'EOF'
  wtapi:
    internal: true
EOF
  fi
}

# The helper CLI installed to /usr/local/bin/ai-panel. __INSTALL_DIR__ is substituted at install time.
gen_cli() {
  cat <<'CLI_EOF'
#!/usr/bin/env bash
# ai-panel — helper for an AI Panel install (generated by install.sh)
# shellcheck disable=SC2015
set -eu
INSTALL_DIR="__INSTALL_DIR__"
GATEWAY="ai-panel-gateway"
INSTALL_URL="https://docs.ai.dtok.io/install.sh"
cd "$INSTALL_DIR" 2>/dev/null || { echo "install dir $INSTALL_DIR not found" >&2; exit 1; }

if ! docker info >/dev/null 2>&1; then
  if [ "$(id -u)" -ne 0 ] && command -v sudo >/dev/null 2>&1; then exec sudo -E "$0" "$@"; fi
  echo "cannot talk to the Docker daemon (is it running? are you root?)" >&2; exit 1
fi

dc() { docker compose --project-directory "$INSTALL_DIR" "$@"; }
env_get() { sed -n "s/^$1=//p" "$INSTALL_DIR/.env" 2>/dev/null | tail -n 1; }
env_set() { # env_set KEY VALUE
  local tmp; tmp=$(mktemp "$INSTALL_DIR/.env.XXXXXX")
  grep -v "^$1=" "$INSTALL_DIR/.env" >"$tmp" || true
  printf '%s=%s\n' "$1" "$2" >>"$tmp"
  chmod 600 "$tmp"; mv "$tmp" "$INSTALL_DIR/.env"
}
volume_name() { printf '%s_gateway_data' "$(dc config --format json 2>/dev/null | sed -n 's/.*"name": *"\([^"]*\)".*/\1/p' | head -n 1)"; }
gateway_image() { docker inspect -f '{{.Config.Image}}' "$GATEWAY" 2>/dev/null || printf '%s:%s' "$(env_get AI_PANEL_IMAGE)" "$(env_get AI_PANEL_VERSION)"; }

wait_healthy() { # wait_healthy [seconds]
  local i=0 max=${1:-120} st
  while [ "$i" -lt "$max" ]; do
    st=$(docker inspect -f '{{if .State.Health}}{{.State.Health.Status}}{{else}}{{.State.Status}}{{end}}' "$GATEWAY" 2>/dev/null || echo missing)
    case "$st" in healthy|running) [ "$st" = healthy ] && return 0 ;; esac
    sleep 2; i=$((i + 2))
  done
  return 1
}

cmd_status() {
  dc ps
  echo
  echo "image:   $(gateway_image)"
  echo "health:  $(docker inspect -f '{{if .State.Health}}{{.State.Health.Status}}{{else}}n/a{{end}}' "$GATEWAY" 2>/dev/null || echo not-running)"
  cmd_version
}
cmd_logs() { dc logs -f --tail 200 "$@"; }
cmd_update_status() {
  docker exec ai-panel-updater /usr/local/bin/ai-panel-updater status 2>/dev/null \
    || { echo "the updater is not running (install without --no-updater, or: ai-panel logs updater)" >&2; exit 1; }
}
cmd_version() {
  docker exec "$GATEWAY" /app/gateway version 2>/dev/null || echo "gateway not running"
}

# do_backup [--keep-stopped]: consistent copy of the sqlite data volume (gateway is stopped briefly).
do_backup() {
  local keep_stopped=0 hot=0 vol img ts file was_running=0
  for a in "$@"; do case "$a" in --keep-stopped) keep_stopped=1 ;; --hot) hot=1 ;; esac; done
  mkdir -p "$INSTALL_DIR/backups"
  vol=$(docker inspect -f '{{range .Mounts}}{{if eq .Destination "/data"}}{{.Name}}{{end}}{{end}}' "$GATEWAY" 2>/dev/null || true)
  [ -n "$vol" ] || vol=$(volume_name)
  img=$(gateway_image)
  ts=$(date -u +%Y%m%d-%H%M%S)
  file="ai-panel-data-$ts.tar.gz"
  if [ "$hot" = 0 ] && [ "$(docker inspect -f '{{.State.Running}}' "$GATEWAY" 2>/dev/null || echo false)" = true ]; then
    was_running=1; dc stop gateway >/dev/null
  fi
  docker run --rm --entrypoint tar -v "$vol:/data:ro" -v "$INSTALL_DIR/backups:/backup" "$img" czf "/backup/$file" -C /data .
  chmod 600 "$INSTALL_DIR/backups/$file"
  if [ "$was_running" = 1 ] && [ "$keep_stopped" = 0 ]; then dc start gateway >/dev/null; fi
  echo "backup: $INSTALL_DIR/backups/$file"
  # keep the 10 newest
  # shellcheck disable=SC2012
  ls -1t "$INSTALL_DIR"/backups/ai-panel-data-*.tar.gz 2>/dev/null | tail -n +11 | while read -r old; do rm -f "$old"; done
}
cmd_backup() { do_backup "$@"; }

cmd_restore() {
  local file=${1:-} yes=${2:-} vol img abs
  [ -n "$file" ] && [ -f "$file" ] || { echo "usage: ai-panel restore <backup.tar.gz> [--yes]" >&2; exit 2; }
  printf '%s' "$(basename "$file")" | grep -Eq '^[A-Za-z0-9._-]+$' || { echo "backup file name may only contain letters, digits . _ -" >&2; exit 2; }
  abs=$(cd "$(dirname "$file")" && pwd)/$(basename "$file")
  if [ "$yes" != "--yes" ]; then
    printf 'This REPLACES all current data with %s. Type "restore" to continue: ' "$abs"
    read -r ans </dev/tty || ans=""
    [ "$ans" = restore ] || { echo aborted; exit 1; }
  fi
  img=$(gateway_image)
  vol=$(docker inspect -f '{{range .Mounts}}{{if eq .Destination "/data"}}{{.Name}}{{end}}{{end}}' "$GATEWAY" 2>/dev/null || true)
  [ -n "$vol" ] || vol=$(volume_name)
  dc stop gateway >/dev/null 2>&1 || true
  docker run --rm --entrypoint sh -v "$vol:/data" -v "$(dirname "$abs"):/backup:ro" "$img" -c \
    "find /data -mindepth 1 -delete && tar xzf /backup/$(basename "$abs") -C /data && chown -R 10001:10001 /data"
  dc up -d gateway
  wait_healthy 120 && echo "restored and healthy" || { echo "gateway did not become healthy; check: ai-panel logs gateway" >&2; exit 1; }
}

cmd_upgrade() {
  local backup=1 a
  if [ "$(env_get AI_PANEL_OFFLINE)" = 1 ]; then
    echo "this is an offline install (no registry access). To upgrade: unpack the newer ai-panel-offline-* bundle and run" >&2
    echo "  sudo bash <bundle>/install.sh --offline        (data is backed up first)" >&2
    exit 1
  fi
  for a in "$@"; do case "$a" in --no-backup) backup=0 ;; esac; done
  if [ -n "${AI_PANEL_VERSION:-}" ]; then
    echo "pinning image tag to AI_PANEL_VERSION=$AI_PANEL_VERSION"
    env_set AI_PANEL_VERSION "$AI_PANEL_VERSION"
  fi
  local -a services=(gateway caddy)
  if dc config --services 2>/dev/null | grep -qx updater; then services+=(updater); fi
  if grep -q '^  watchtower:' "$INSTALL_DIR/docker-compose.yml" 2>/dev/null; then
    echo "note: this install still uses Watchtower. Re-run the installer to switch to the AI Panel updater" >&2
    echo "      (health-gated upgrades with automatic rollback): curl -fsSL $INSTALL_URL | bash" >&2
  fi
  echo "pulling images..."
  dc pull "${services[@]}"
  if [ "$backup" = 1 ]; then do_backup --keep-stopped; fi
  dc up -d --remove-orphans
  docker image prune -f >/dev/null 2>&1 || true
  if wait_healthy 120; then
    echo "upgrade complete:"; cmd_version
  else
    echo "gateway not healthy after upgrade. Roll back with: AI_PANEL_VERSION=<previous tag> ai-panel upgrade" >&2
    echo "(data backup, if taken, is in $INSTALL_DIR/backups)" >&2
    exit 1
  fi
}
cmd_restart() { dc restart gateway; wait_healthy 120 && echo healthy || { echo "not healthy" >&2; exit 1; }; }

cmd_passwd() {
  local user=${1:-admin}
  if [ "$#" -gt 0 ]; then shift; fi
  # Also lifts the failed-login lock of that account; extra flags go through (e.g. --reset-mfa).
  # Run as the unprivileged app user so database files keep correct ownership.
  docker exec -u 10001 -e AI_PANEL_NEW_PASSWORD="${AI_PANEL_NEW_PASSWORD:-}" "$GATEWAY" /app/gateway admin-reset-password --user "$user" "$@"
}

cmd_uninstall() {
  local purge=0 a
  for a in "$@"; do case "$a" in --purge) purge=1 ;; esac; done
  if [ "$purge" = 1 ]; then
    printf 'This DELETES the database and all backups in %s. Type "purge" to continue: ' "$INSTALL_DIR"
    read -r ans </dev/tty || ans=""
    [ "$ans" = purge ] || { echo aborted; exit 1; }
    dc down -v --remove-orphans
    rm -f /usr/local/bin/ai-panel
    cd /; rm -rf "$INSTALL_DIR"
  else
    dc down --remove-orphans
    rm -f /usr/local/bin/ai-panel
    echo "containers removed; data volumes and $INSTALL_DIR kept (re-run install.sh to bring it back)"
  fi
}

cmd_help() {
  cat <<EOF
ai-panel — manage your AI Panel install ($INSTALL_DIR)

  status              containers, health, version
  logs [service]      follow logs (gateway|caddy|updater)
  version             running gateway version
  update-status       last console / automatic upgrade result of the updater (state, rollback reason, log)
  upgrade [--no-backup]  (offline installs: see \`install.sh --offline\`) pull newest images for the configured tag, back up data, restart (no health gate:
                      the console button / automatic upgrades use the updater, which rolls a bad version back)
                      pin / roll back:  AI_PANEL_VERSION=v0.2.0 ai-panel upgrade
  backup [--hot]      tar the data volume into $INSTALL_DIR/backups (brief gateway stop unless --hot)
  restore <file> [--yes]  replace data with a backup
  restart             restart the gateway
  passwd [user] [--reset-mfa]
                      reset a console password (default admin) and lift its login lock; prints a random
                      one unless AI_PANEL_NEW_PASSWORD is set; --reset-mfa also turns two-factor off
  uninstall [--purge] remove containers (and data/volumes with --purge)
  help

Re-run the installer to change domain / options:  curl -fsSL $INSTALL_URL | bash -s -- --domain example.com
EOF
}

sub=${1:-help}
if [ $# -gt 0 ]; then shift; fi
case "$sub" in
  status) cmd_status ;;
  logs) cmd_logs "$@" ;;
  version) cmd_version ;;
  update-status) cmd_update_status ;;
  upgrade) cmd_upgrade "$@" ;;
  backup) cmd_backup "$@" ;;
  restore) cmd_restore "$@" ;;
  restart) cmd_restart ;;
  passwd) cmd_passwd "$@" ;;
  uninstall) cmd_uninstall "$@" ;;
  help|-h|--help) cmd_help ;;
  *) cmd_help >&2; exit 2 ;;
esac
CLI_EOF
}

# --------------------------------------------------------------- writers ---
# write_file <mode> <dest>  (content on stdin)
write_file() {
  local mode=$1 dest=$2 tmp
  tmp=$(mktemp)
  cat >"$tmp"
  if [ "$DRY_RUN" = 1 ]; then
    printf '  [dry-run] would write %s (mode %s, %s bytes)\n' "$dest" "$mode" "$(wc -c <"$tmp" | tr -d ' ')"
    case "$dest" in
      *.env) sed -E 's/^((JWT_SECRET|AI_PANEL_SECRET_KEY|AI_PANEL_ADMIN_PASSWORD|AI_PANEL_UPDATER_TOKEN|WATCHTOWER_HTTP_API_TOKEN)=).*/\1********/' "$tmp" | sed 's/^/      | /' ;;
      *) sed 's/^/      | /' "$tmp" ;;
    esac
  else
    if [ -f "$dest" ] && ! cmp -s "$tmp" "$dest"; then
      as_root cp -p "$dest" "$dest.bak" 2>/dev/null || true
    fi
    as_root install -m "$mode" "$tmp" "$dest"
  fi
  rm -f "$tmp"
}

# Remove the first-boot admin password from .env once the database has been seeded.
strip_admin_password() {
  [ "$DRY_RUN" = 0 ] || return 0
  [ -n "$(env_get AI_PANEL_ADMIN_PASSWORD)" ] || return 0
  local tmp; tmp=$(mktemp)
  as_root cat "$ENV_FILE" | grep -v '^AI_PANEL_ADMIN_PASSWORD=' | grep -v '^# First-boot admin password' \
    | grep -v '^# after the first successful start' >"$tmp" || true
  as_root install -m 600 "$tmp" "$ENV_FILE"
  rm -f "$tmp"
}

install_cli() {
  if [ "$DRY_RUN" = 1 ]; then
    printf '  [dry-run] would install helper CLI to %s\n' "$CLI_PATH"
    return 0
  fi
  local tmp; tmp=$(mktemp)
  gen_cli | sed "s|__INSTALL_DIR__|$INSTALL_DIR|g" >"$tmp"
  if as_root install -m 0755 "$tmp" "$CLI_PATH" 2>/dev/null; then
    :
  else
    warn "could not write $CLI_PATH; helper CLI not installed (use: docker compose --project-directory $INSTALL_DIR ...)"
  fi
  rm -f "$tmp"
}

dc() { as_root docker compose --project-directory "$INSTALL_DIR" "$@"; }

wait_for_gateway() {
  [ "$DRY_RUN" = 0 ] || { printf '  [dry-run] would wait for %s to report healthy\n' "$GATEWAY_CONTAINER"; return 0; }
  info "Waiting for the gateway to become healthy (up to 3 minutes)"
  local i=0 st
  while [ "$i" -lt 180 ]; do
    st=$(as_root docker inspect -f '{{if .State.Health}}{{.State.Health.Status}}{{else}}{{.State.Status}}{{end}}' "$GATEWAY_CONTAINER" 2>/dev/null || echo missing)
    if [ "$st" = healthy ]; then return 0; fi
    if [ "$st" = exited ] || [ "$st" = dead ]; then break; fi
    sleep 3; i=$((i + 3))
  done
  warn "gateway did not become healthy. Last logs:"
  dc logs --tail 40 gateway || true
  die "installation incomplete — fix the cause above and re-run this installer (data and .env are preserved)"
}

# ------------------------------------------------------- offline bundle ---
bundle_get() { # bundle_get <KEY>  (reads bundle.env without sourcing it)
  sed -n "s/^$1=//p" "$BUNDLE_DIR/bundle.env" | tail -n 1
}

verify_bundle_checksums() { # verify_bundle_checksums <dir>
  local dir=$1
  if [ ! -f "$dir/SHA256SUMS" ]; then warn "bundle has no SHA256SUMS; integrity not checked"; return 0; fi
  if have sha256sum; then
    (cd "$dir" && sha256sum -c SHA256SUMS >/dev/null 2>&1) || die "bundle checksum mismatch: the files are corrupted or were modified. Copy the bundle again (and compare the .sha256 published with the release)."
  elif have shasum; then
    (cd "$dir" && shasum -a 256 -c SHA256SUMS >/dev/null 2>&1) || die "bundle checksum mismatch: the files are corrupted or were modified."
  else
    warn "neither sha256sum nor shasum found; bundle integrity not checked"
  fi
}

# Locate + validate the bundle and derive image / version from it. Sets BUNDLE_DIR, PIN_VERSION, IMAGE.
prepare_offline() {
  [ "$OFFLINE" = 1 ] || return 0
  local src=$BUNDLE self
  self="${BASH_SOURCE[0]:-}"
  if [ -z "$src" ] && [ -n "$self" ] && [ -f "$(dirname "$self")/images.tar" ]; then
    src=$(cd "$(dirname "$self")" && pwd)
  fi
  if [ -z "$src" ]; then
    # reconfigure an existing offline install (domain, port, certificate) with the images already on the host
    [ -n "$(env_get AI_PANEL_VERSION)" ] || die "--offline needs the offline bundle: run install.sh from the unpacked ai-panel-offline-* directory, or pass --bundle <ai-panel-offline-*.tar.gz>"
    info "Offline: no bundle given, reusing the images already on this host"
    return 0
  fi
  if [ -f "$src" ]; then
    case "$src" in *.tar.gz|*.tgz) ;; *) die "--bundle must be an ai-panel-offline-*.tar.gz file or an unpacked directory" ;; esac
    BUNDLE_TMP=$(mktemp -d "${TMPDIR:-/tmp}/ai-panel-bundle.XXXXXX")
    trap 'rm -rf "$BUNDLE_TMP"' EXIT
    info "Unpacking $src"
    tar -xzf "$src" -C "$BUNDLE_TMP" || die "could not unpack $src"
    local f; f=$(find "$BUNDLE_TMP" -maxdepth 2 -name bundle.env | head -n 1)
    [ -n "$f" ] || die "$src is not an AI Panel offline bundle (no bundle.env)"
    src=$(dirname "$f")
  fi
  [ -d "$src" ] && [ -f "$src/bundle.env" ] && [ -f "$src/images.tar" ] || die "'$src' is not an AI Panel offline bundle (needs bundle.env and images.tar)"
  BUNDLE_DIR=$src
  [ "$(bundle_get BUNDLE_FORMAT)" = 1 ] || die "unsupported bundle format '$(bundle_get BUNDLE_FORMAT)': use the install.sh that ships inside the bundle"
  local bver barch bimg
  bver=$(bundle_get BUNDLE_VERSION); barch=$(bundle_get BUNDLE_ARCH); bimg=$(bundle_get GATEWAY_IMAGE)
  valid_tag "$bver" || die "bundle has an invalid version '$bver'"
  valid_image "$bimg" || die "bundle has an invalid image '$bimg'"
  [ "$barch" = "$ARCH" ] || die "this bundle is for $barch but the server is $ARCH: build or download the $ARCH bundle"
  if [ -n "$PIN_VERSION" ] && [ "$PIN_VERSION" != "$bver" ]; then die "--version $PIN_VERSION does not match the bundle ($bver)"; fi
  verify_bundle_checksums "$BUNDLE_DIR"
  PIN_VERSION=$bver
  [ -n "$IMAGE" ] || IMAGE=$bimg
  info "Offline bundle: AI Panel $bver ($barch)"
}

load_bundle_images() {
  [ -n "$BUNDLE_DIR" ] || return 0
  info "Loading images from the bundle (no network)"
  if [ "$DRY_RUN" = 1 ]; then
    printf '  [dry-run] docker load -i %s/images.tar\n' "$BUNDLE_DIR"
    return 0
  fi
  as_root docker load -i "$BUNDLE_DIR/images.tar" >/dev/null || die "docker load failed (disk full? corrupted bundle?)"
  as_root docker image inspect "$IMAGE:$AI_PANEL_VERSION_TAG" >/dev/null 2>&1 \
    || die "image $IMAGE:$AI_PANEL_VERSION_TAG is not in the bundle (was --image changed?)"
}

# Install / rotate the operator's TLS certificate (--cert/--key).
install_tls_files() {
  [ -n "$TLS_CERT_SRC" ] || return 0
  run_root mkdir -p "$INSTALL_DIR/certs"
  if [ "$DRY_RUN" = 1 ]; then
    printf '  [dry-run] install %s -> %s/certs/server.crt, %s -> %s/certs/server.key (mode 600)\n' "$TLS_CERT_SRC" "$INSTALL_DIR" "$TLS_KEY_SRC" "$INSTALL_DIR"
    return 0
  fi
  as_root install -m 644 "$TLS_CERT_SRC" "$INSTALL_DIR/certs/server.crt"
  as_root install -m 600 "$TLS_KEY_SRC" "$INSTALL_DIR/certs/server.key"
  TLS_UPDATED=1
}

# ------------------------------------------------------------------ main ---
do_install() {
  prepare_offline
  resolve_config

  info "Install dir: $INSTALL_DIR"
  info "Image: $IMAGE:$AI_PANEL_VERSION_TAG (channel: $CHANNEL)"
  if [ -n "$DOMAIN" ]; then info "Endpoint: https://$DOMAIN (automatic HTTPS)"; else info "Endpoint: http://<server-ip>:$HTTP_PORT (no TLS — use --domain for HTTPS)"; fi
  if [ "$OFFLINE" = 1 ]; then info "Mode: offline (no registry, GitHub or Let's Encrypt access needed)"; fi
  if [ "$UPDATER" = 1 ]; then info "Auto-upgrade: AI Panel updater enabled ($UPDATER_IMAGE)"; elif [ "$OFFLINE" = 1 ]; then info "Auto-upgrade: not available offline (unpack a newer bundle and re-run this installer)"; else info "Auto-upgrade: disabled (upgrade manually with: ai-panel upgrade)"; fi

  if [ "$DRY_RUN" = 0 ]; then
    for p in $([ -n "$DOMAIN" ] && echo "80 443" || echo "$HTTP_PORT"); do
      if port_in_use "$p" && ! as_root docker ps --format '{{.Names}} {{.Ports}}' 2>/dev/null | grep -q "ai-panel-caddy.*:$p->"; then
        warn "port $p is already in use by another process; Caddy will fail to bind it"
      fi
    done
  fi

  if [ "$OFFLINE" = 1 ]; then
    # images first: a bad bundle must fail before anything on disk or in the running install changes
    load_bundle_images
    if [ "$DRY_RUN" = 0 ] && [ -n "$PREV_TAG" ] && [ "$PREV_TAG" != "$AI_PANEL_VERSION_TAG" ] && [ -x "$CLI_PATH" ] \
       && [ "${AI_PANEL_SKIP_BACKUP:-0}" != 1 ]; then
      info "Backing up the data before switching $PREV_TAG -> $AI_PANEL_VERSION_TAG"
      as_root "$CLI_PATH" backup --keep-stopped || die "backup failed; nothing was changed. Fix the cause, or re-run with AI_PANEL_SKIP_BACKUP=1 to continue without a backup."
    fi
  fi

  run_root mkdir -p "$INSTALL_DIR" "$INSTALL_DIR/backups"
  run_root chmod 755 "$INSTALL_DIR"
  install_tls_files
  gen_env       | write_file 600 "$ENV_FILE"
  gen_compose   | write_file 644 "$COMPOSE_FILE"
  gen_caddyfile | write_file 644 "$CADDY_FILE"

  if [ "$OFFLINE" = 1 ]; then
    info "Offline: not pulling images"
  else
    info "Pulling images"
    if [ "$DRY_RUN" = 1 ]; then
      printf '  [dry-run] docker compose --project-directory %s pull\n' "$INSTALL_DIR"
    elif ! dc pull; then
      die "image pull failed. If $IMAGE:$AI_PANEL_VERSION_TAG (or the updater image $UPDATER_IMAGE) is not public yet, the owner must publish a release and set the GHCR packages to public (see docs/DEPLOY.md). On a server without internet access use: install.sh --offline"
    fi
  fi

  info "Starting services"
  local pull_flag=""
  if [ "$OFFLINE" = 1 ]; then pull_flag="--pull never"; fi
  if [ "$DRY_RUN" = 1 ]; then
    printf '  [dry-run] docker compose --project-directory %s up -d --remove-orphans %s\n' "$INSTALL_DIR" "$pull_flag"
  else
    if [ "$MIGRATING_WATCHTOWER" = 1 ]; then
      info "Migrating from Watchtower to the AI Panel updater (the old watchtower container is removed; data and secrets are kept)"
    fi
    # shellcheck disable=SC2086  # pull_flag is empty or the two words "--pull never"
    dc up -d --remove-orphans $pull_flag
    # a rotated certificate is only read when Caddy starts
    if [ "$TLS_UPDATED" = 1 ]; then dc restart caddy >/dev/null 2>&1 || true; fi
    # Only Watchtower used this network. Best-effort and unconditional: a first, failed migration attempt
    # rewrites .env, so a re-run no longer knows it is a migration.
    as_root docker network rm ai-panel_egress >/dev/null 2>&1 || true
  fi
  wait_for_gateway
  install_cli

  local running_version="(dry-run)"
  if [ "$DRY_RUN" = 0 ]; then
    running_version=$(as_root docker exec "$GATEWAY_CONTAINER" /app/gateway version 2>/dev/null || echo "unknown")
  fi

  local url
  if [ -n "$DOMAIN" ]; then url="https://$DOMAIN"; else
    local ip; ip=$(hostname -I 2>/dev/null | awk '{print $1}' || true)
    [ -n "${ip:-}" ] || ip="<server-ip>"
    if [ "$HTTP_PORT" = 80 ]; then url="http://$ip"; else url="http://$ip:$HTTP_PORT"; fi
  fi

  printf '\n%s========================================%s\n' "$C_GRN" "$C_OFF"
  printf '%s AI Panel is running%s  (%s)\n' "$C_BLD" "$C_OFF" "$running_version"
  printf '%s========================================%s\n' "$C_GRN" "$C_OFF"
  printf '  URL:       %s\n' "$url"
  if [ "$ADMIN_PASSWORD_NEW" = 1 ] || { [ -n "$ADMIN_PASSWORD" ] && [ "$DRY_RUN" = 0 ]; }; then
    printf '  Username:  admin\n'
    if [ "$DRY_RUN" = 1 ]; then printf '  Password:  (generated at install time)\n'; else
      printf '  Password:  %s%s%s\n' "$C_BLD" "$ADMIN_PASSWORD" "$C_OFF"
      printf '  %s^ shown only once — save it now (it is not stored anywhere readable).%s\n' "$C_YEL" "$C_OFF"
      printf '  %s  Locked out or forgot it later?  ai-panel passwd   (add --reset-mfa if 2FA is lost)%s\n' "$C_YEL" "$C_OFF"
    fi
  else
    printf '  Login:     unchanged (existing install). Forgot it / locked out? run: ai-panel passwd\n'
  fi
  strip_admin_password
  printf '\nNext steps:\n'
  printf '  1. Sign in and add an upstream provider key (Providers), then create a Panel key.\n'
  if [ -z "$DOMAIN" ] && [ "$OFFLINE" = 1 ]; then
    printf '  2. HTTPS: re-run  bash install.sh --offline --domain your.host --cert server.crt --key server.key  (or use your own TLS proxy).\n'
  elif [ -z "$DOMAIN" ]; then
    printf '  2. Point a domain at this server and re-run:  bash install.sh --domain your.domain --email you@example.com\n'
  elif [ "$TLS_CUSTOM" = 1 ]; then
    printf '  2. Make sure %s resolves to this server (internal DNS / hosts) and ports 80/443 are open; clients must trust your CA.\n' "$DOMAIN"
  else
    printf '  2. Make sure DNS for %s resolves here and ports 80/443 are open; first HTTPS cert can take ~1 min.\n' "$DOMAIN"
  fi
  if [ "$UPDATER" = 1 ]; then
    printf '  3. Updates: checked every %ss automatically, or click "Upgrade now" in the console update notice.\n' "$UPDATE_INTERVAL"
    printf '     A new version that fails its health check is rolled back automatically (ai-panel update-status).\n'
  elif [ "$OFFLINE" = 1 ]; then
    printf '  3. Updates: offline install. Unpack a newer ai-panel-offline-* bundle and run  sudo bash <bundle>/install.sh --offline  (data is backed up first).\n'
  else
    printf '  3. Updates: run  ai-panel upgrade  when a new version is announced.\n'
  fi
  printf '  Manage:  ai-panel status | logs | upgrade | backup | restore | passwd | uninstall\n'
  printf '  Docs:    https://github.com/%s/blob/main/docs/DEPLOY.md\n\n' "ai-dashboad/ai-panel"
}

do_uninstall() {
  [ "$INSTALL_DIR_SET" = 1 ] || resolve_install_dir
  info "Uninstalling AI Panel from $INSTALL_DIR"
  if [ "$PURGE" = 1 ] && [ "$ASSUME_YES" = 0 ] && [ "$DRY_RUN" = 0 ]; then
    if [ -r /dev/tty ]; then
      printf 'This permanently DELETES the database, backups and %s. Type "purge" to continue: ' "$INSTALL_DIR" >/dev/tty
      read -r ans </dev/tty || ans=""
      [ "$ans" = purge ] || die "aborted"
    else
      die "--purge needs confirmation: re-run with --yes"
    fi
  fi
  if [ -f "$COMPOSE_FILE" ]; then
    if [ "$PURGE" = 1 ]; then
      if [ "$DRY_RUN" = 1 ]; then printf '  [dry-run] docker compose down -v --remove-orphans\n'; else dc down -v --remove-orphans || true; fi
    else
      if [ "$DRY_RUN" = 1 ]; then printf '  [dry-run] docker compose down --remove-orphans\n'; else dc down --remove-orphans || true; fi
    fi
  else
    warn "no compose file at $COMPOSE_FILE (nothing to stop)"
  fi
  run_root rm -f "$CLI_PATH"
  if [ "$PURGE" = 1 ]; then
    run_root rm -rf "$INSTALL_DIR"
    info "Purged. All data removed."
  else
    info "Removed containers and helper CLI. Data volumes and $INSTALL_DIR were kept (add --purge to delete)."
  fi
}

main() {
  parse_args "$@"
  if [ "$DRY_RUN" = 1 ]; then info "DRY RUN — no changes will be made"; fi
  detect_platform
  if [ -n "$INSTALL_DIR" ]; then resolve_install_dir; fi
  setup_privileges
  if [ "$UNINSTALL" = 1 ]; then
    do_uninstall
    exit 0
  fi
  [ "$INSTALL_DIR_SET" = 1 ] || resolve_install_dir
  # an install made with --offline stays offline until --online is given
  [ -n "$OFFLINE" ] || OFFLINE=$(env_get AI_PANEL_OFFLINE)
  [ "$OFFLINE" = 1 ] || OFFLINE=0
  if [ "$DRY_RUN" = 1 ] && ! have docker; then
    printf '  [dry-run] would install Docker via get.docker.com (not found)\n'
  else
    install_docker
  fi
  do_install
}

# Allow `source install.sh` from deploy/test-install.sh without running main.
if [ "${AI_PANEL_INSTALL_SOURCED:-0}" != 1 ]; then
  main "$@"
fi
