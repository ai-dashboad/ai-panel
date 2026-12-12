#!/usr/bin/env bash
# Smoke test for deploy/install.sh — no Docker daemon, no root, nothing installed.
# Sources the installer, runs every generator into a temp dir, validates the output
# (docker compose config when the docker CLI exists, shellcheck + bash -n on generated scripts)
# and exercises dry-run, argument validation and the .env merge logic.
# shellcheck disable=SC2015  # `a && ok || bad` is the intended test idiom
set -eu
cd "$(dirname "$0")/.."
TMP=$(mktemp -d)
trap 'rm -rf "$TMP"' EXIT

PASS=0; FAIL=0
ok()   { PASS=$((PASS + 1)); printf '  ok   %s\n' "$1"; }
bad()  { FAIL=$((FAIL + 1)); printf '  FAIL %s\n' "$1"; }
check() { # check "name" cmd...
  local name=$1; shift
  if "$@" >/dev/null 2>&1; then ok "$name"; else bad "$name"; fi
}
expect_fail() { local name=$1; shift; if "$@" >/dev/null 2>&1; then bad "$name (should have failed)"; else ok "$name"; fi; }

export AI_PANEL_INSTALL_SOURCED=1
# shellcheck disable=SC1091
. deploy/install.sh

gen_variant() { # gen_variant <dir> <domain> <watchtower> <email>
  local dir=$1
  mkdir -p "$dir"
  DOMAIN=$2; WATCHTOWER=$3; EMAIL=${4:-}
  INSTALL_DIR=$dir; INSTALL_DIR_SET=1
  ENV_FILE="$dir/.env"; COMPOSE_FILE="$dir/docker-compose.yml"; CADDY_FILE="$dir/Caddyfile"
  IMAGE=$DEFAULT_IMAGE; CHANNEL=latest; AI_PANEL_VERSION_TAG=latest; HTTP_PORT=8080
  JWT_SECRET=$(rand_alnum 64); ADMIN_PASSWORD=$(rand_alnum 20); WT_TOKEN=$(rand_alnum 40)
  UPDATE_INTERVAL=21600; UPDATE_CHECK=1; DEMO_SEED=0; DEMO_CHAT=0
  gen_env >"$dir/.env"; gen_compose >"$dir/docker-compose.yml"; gen_caddyfile >"$dir/Caddyfile"
}

echo "== generators"
s1=$(rand_alnum 32); s2=$(rand_alnum 32)
[ "${#s1}" = 32 ] && [ "$s1" != "$s2" ] && ok "rand_alnum 32 chars, non-repeating" || bad "rand_alnum"
printf '%s' "$s1" | grep -Eq '^[A-Za-z0-9]{32}$' && ok "rand_alnum is shell/.env-safe" || bad "rand_alnum charset"

gen_variant "$TMP/full" example.com 1 me@x.com
gen_variant "$TMP/nodomain" "" 1 ""
gen_variant "$TMP/nowt" example.com 0 ""
gen_variant "$TMP/plain-nowt" "" 0 ""

grep -q '^email me@x.com' <(sed 's/^[[:space:]]*//' "$TMP/full/Caddyfile") && ok "Caddyfile has ACME email" || bad "Caddyfile email"
grep -q '^example.com {' "$TMP/full/Caddyfile" && ok "Caddyfile domain site" || bad "Caddyfile domain site"
grep -q '^:80 {' "$TMP/nodomain/Caddyfile" && grep -q auto_https "$TMP/nodomain/Caddyfile" && ok "Caddyfile plain-HTTP mode" || bad "Caddyfile plain"
grep -q '443' "$TMP/nodomain/docker-compose.yml" && bad "no-domain compose must not publish 443" || ok "no-domain compose publishes only HTTP"
grep -q 'watchtower:' "$TMP/nowt/docker-compose.yml" && bad "--no-watchtower still has watchtower" || ok "--no-watchtower omits watchtower"
grep -q 'wtapi' "$TMP/nowt/docker-compose.yml" && bad "--no-watchtower still has wtapi network" || ok "--no-watchtower omits wtapi network"
grep -q 'WATCHTOWER_HTTP_API_URL=' "$TMP/nowt/.env" && bad ".env has watchtower URL without watchtower" || ok ".env omits watchtower URL when disabled"
grep -Eq '^AI_PANEL_DEMO_SEED=0$' "$TMP/full/.env" && grep -Eq '^AI_PANEL_DEMO_CHAT=0$' "$TMP/full/.env" && ok "demo disabled by default" || bad "demo defaults"
grep -q 'com.centurylinklabs.watchtower.enable=true' "$TMP/full/docker-compose.yml" && ok "gateway carries watchtower label" || bad "watchtower label"
if grep -q '"8080:8080"' "$TMP/full/docker-compose.yml" || grep -Eq '^\s+ports:' <(awk '/watchtower:/{f=1} f' "$TMP/full/docker-compose.yml"); then
  bad "gateway/watchtower must not publish ports"
else ok "gateway and watchtower publish no host ports"; fi

REF=deploy/docker-compose.install.yml
if [ "${1:-}" = "--update-reference" ]; then cp "$TMP/full/docker-compose.yml" "$REF"; echo "updated $REF"; fi
if diff -q "$TMP/full/docker-compose.yml" "$REF" >/dev/null 2>&1; then ok "deploy/docker-compose.install.yml matches generator"; else bad "reference compose drifted (run: deploy/test-install.sh --update-reference)"; fi

echo "== compose validation"
if have docker && docker compose version >/dev/null 2>&1; then
  for v in full nodomain nowt plain-nowt; do
    if (cd "$TMP/$v" && docker compose --env-file .env config -q) 2>"$TMP/err"; then ok "docker compose config ($v)"; else bad "docker compose config ($v): $(cat "$TMP/err")"; fi
  done
  # watchtower token must be required when watchtower is enabled
  grep -v '^WATCHTOWER_HTTP_API_TOKEN=' "$TMP/full/.env" >"$TMP/full/.env.notoken"
  if (cd "$TMP/full" && docker compose --env-file .env.notoken config -q) >/dev/null 2>&1; then bad "missing watchtower token should fail compose"; else ok "compose refuses to start watchtower without token"; fi
else
  echo "  (docker CLI not found — skipped)"
fi

echo "== helper CLI"
INSTALL_DIR=/opt/ai-panel-test
gen_cli | sed "s|__INSTALL_DIR__|$INSTALL_DIR|g" >"$TMP/ai-panel"
check "helper CLI bash -n" bash -n "$TMP/ai-panel"
if have shellcheck; then check "helper CLI shellcheck" shellcheck "$TMP/ai-panel"; else echo "  (shellcheck missing — skipped)"; fi
grep -q '__INSTALL_DIR__' "$TMP/ai-panel" && bad "placeholder left in CLI" || ok "CLI placeholder substituted"
bash "$TMP/ai-panel" help >/dev/null 2>&1 || true   # install dir missing → must exit non-zero cleanly, not crash
out=$(bash "$TMP/ai-panel" help 2>&1 || true)
printf '%s' "$out" | grep -q 'not found' && ok "CLI reports missing install dir" || bad "CLI missing-dir message"

echo "== static analysis of installer"
check "install.sh bash -n" bash -n deploy/install.sh
check "entrypoint.sh bash -n" bash -n deploy/docker/entrypoint.sh
if have shellcheck; then
  check "install.sh shellcheck" shellcheck -x deploy/install.sh
  check "entrypoint.sh shellcheck" shellcheck deploy/docker/entrypoint.sh
  check "test-install.sh shellcheck" shellcheck -x deploy/test-install.sh
fi

echo "== validation / merge logic"
for d in "bad_domain" "-x.com" "a..com" "no_tld"; do
  valid_domain "$d" && bad "valid_domain accepted $d" || ok "valid_domain rejects $d"
done
valid_domain "api.example.co.uk" && ok "valid_domain accepts api.example.co.uk" || bad "valid_domain subdomain"
valid_email "a@b.co" && ok "valid_email" || bad "valid_email"
valid_dir "/opt/ai-panel" && ! valid_dir "/opt/ai panel; rm -rf /" && ok "valid_dir blocks injection" || bad "valid_dir"
valid_port 8080 && ! valid_port 70000 && ! valid_port abc && ok "valid_port" || bad "valid_port"

# env merge: existing secrets survive, custom keys are preserved
MERGE="$TMP/merge"; mkdir -p "$MERGE"
printf 'JWT_SECRET=keepme123\nWATCHTOWER_HTTP_API_TOKEN=tok999\nAI_PANEL_DOMAIN=old.example.com\nMY_CUSTOM=hello\nAI_PANEL_UPDATE_INTERVAL=3600\n' >"$MERGE/.env"
(
  DOMAIN=""; EMAIL=""; INSTALL_DIR="$MERGE"; CHANNEL=""; PIN_VERSION=""; HTTP_PORT=""; WATCHTOWER=""; IMAGE=""
  INSTALL_DIR_SET=1; ENV_FILE="$MERGE/.env"; COMPOSE_FILE="$MERGE/docker-compose.yml"; CADDY_FILE="$MERGE/Caddyfile"
  unset AI_PANEL_VERSION || true
  resolve_config
  [ "$JWT_SECRET" = keepme123 ] && [ "$WT_TOKEN" = tok999 ] && [ "$DOMAIN" = old.example.com ] || exit 1
  [ -z "$ADMIN_PASSWORD" ] && [ "$ADMIN_PASSWORD_NEW" = 0 ] || exit 2   # existing install: no new admin password
  [ "$UPDATE_INTERVAL" = 3600 ] || exit 3
  gen_env >"$MERGE/.env.new"
  grep -q '^MY_CUSTOM=hello' "$MERGE/.env.new" || exit 4
  grep -q '^JWT_SECRET=keepme123' "$MERGE/.env.new" || exit 5
) && ok "re-run keeps secrets, domain, interval and custom env keys" || bad "env merge (exit $?)"

# explicit --version pin and channel handling
(
  DOMAIN=""; EMAIL=""; INSTALL_DIR="$MERGE"; CHANNEL=""; PIN_VERSION="v0.2.0"; HTTP_PORT=""; WATCHTOWER=""; IMAGE=""
  INSTALL_DIR_SET=1; ENV_FILE="$MERGE/.env"
  unset AI_PANEL_VERSION || true
  resolve_config
  [ "$AI_PANEL_VERSION_TAG" = v0.2.0 ]
) && ok "--version pins the image tag" || bad "--version pin"

(
  DOMAIN="x.com"; EMAIL=""; INSTALL_DIR="$MERGE"; CHANNEL=""; PIN_VERSION=""; HTTP_PORT="8080"; WATCHTOWER=""; IMAGE=""
  INSTALL_DIR_SET=1; ENV_FILE="$TMP/none/.env"
  resolve_config
  [ "$HTTP_PORT" = 80 ] && [ "$ADMIN_PASSWORD_NEW" = 1 ] && [ "${#ADMIN_PASSWORD}" = 20 ] && [ "${#JWT_SECRET}" = 64 ]
) 2>/dev/null && ok "fresh install: generated secrets; --port ignored with --domain" || bad "fresh install resolve"

echo "== dry-run end-to-end"
DR="$TMP/dry"
if env -u AI_PANEL_INSTALL_SOURCED bash deploy/install.sh --dry-run --domain example.com --email me@x.com --dir "$DR" >"$TMP/dry.out" 2>&1; then ok "install --dry-run exits 0"; else bad "install --dry-run"; cat "$TMP/dry.out"; fi
[ ! -e "$DR" ] && ok "dry-run created nothing" || bad "dry-run wrote to disk"
grep -q 'would write' "$TMP/dry.out" && grep -q 'docker-compose.yml' "$TMP/dry.out" && ok "dry-run lists planned writes" || bad "dry-run output"
grep -Eq 'JWT_SECRET=[A-Za-z0-9]{20,}' "$TMP/dry.out" && bad "dry-run leaked a secret" || ok "dry-run masks secrets"
env -u AI_PANEL_INSTALL_SOURCED bash deploy/install.sh --dry-run --uninstall --purge --dir "$DR" >"$TMP/un.out" 2>&1 && ok "uninstall --dry-run exits 0" || bad "uninstall dry-run"
expect_fail "unknown flag rejected" env -u AI_PANEL_INSTALL_SOURCED bash deploy/install.sh --dry-run --bogus
expect_fail "bad domain rejected" env -u AI_PANEL_INSTALL_SOURCED bash deploy/install.sh --dry-run --domain 'bad domain'
expect_fail "bad channel rejected" env -u AI_PANEL_INSTALL_SOURCED bash deploy/install.sh --dry-run --channel nightly
expect_fail "relative --dir rejected" env -u AI_PANEL_INSTALL_SOURCED bash deploy/install.sh --dry-run --dir relative/path
expect_fail "--dir injection rejected" env -u AI_PANEL_INSTALL_SOURCED bash deploy/install.sh --dry-run --dir '/tmp/x;rm -rf /'

echo "== real run against a fake docker (no daemon)"
FAKE="$TMP/fakebin"; mkdir -p "$FAKE"
cat >"$FAKE/docker" <<'SHIM'
#!/bin/sh
echo "docker $*" >>"${FAKE_DOCKER_LOG:?}"
case "$1" in
  --version) echo "Docker version 99.0.0, build fake" ;;
  compose) : ;;
  inspect)
    case "$*" in
      *State.Running*) echo true ;;
      *Destination*) echo ai-panel_gateway_data ;;
      *Config.Image*) echo ghcr.io/ai-dashboad/ai-panel:latest ;;
      *) echo healthy ;;
    esac ;;
  exec) echo "ai-panel 9.9.9 (commit abc, built now)" ;;
  run)
    # emulate "tar czf /backup/<file>" so the backup flow produces a real file
    host=""; file=""; prev=""
    for a in "$@"; do
      case "$prev" in -v) case "$a" in *:/backup*) host=${a%%:/backup*} ;; esac ;; esac
      case "$a" in /backup/*.tar.gz) file=${a#/backup/} ;; esac
      prev=$a
    done
    if [ -n "$host" ] && [ -n "$file" ]; then echo fake-archive >"$host/$file"; fi ;;
esac
exit 0
SHIM
chmod +x "$FAKE/docker"
RUNDIR="$TMP/real"; export FAKE_DOCKER_LOG="$TMP/docker.log"; : >"$FAKE_DOCKER_LOG"
run_installer() { PATH="$FAKE:$PATH" AI_PANEL_INSTALL_NO_SUDO=1 AI_PANEL_CLI_PATH="$TMP/bin-ai-panel" env -u AI_PANEL_INSTALL_SOURCED bash deploy/install.sh --dir "$RUNDIR" "$@"; }
if run_installer --domain example.com --email me@x.com >"$TMP/run1.out" 2>&1; then ok "first install exits 0"; else bad "first install"; cat "$TMP/run1.out"; fi
[ -f "$RUNDIR/.env" ] && [ -f "$RUNDIR/docker-compose.yml" ] && [ -f "$RUNDIR/Caddyfile" ] && ok "files written" || bad "files missing"
[ "$(stat -c %a "$RUNDIR/.env" 2>/dev/null || stat -f %Lp "$RUNDIR/.env")" = 600 ] && ok ".env is mode 600" || bad ".env permissions"
PW=$(sed -n 's/^  Password:  //p' "$TMP/run1.out" | tr -d '\033' | sed 's/\[[0-9;]*m//g' | head -n1)
[ "${#PW}" -ge 20 ] && ok "admin password printed once" || bad "admin password not printed ($PW)"
grep -q '^AI_PANEL_ADMIN_PASSWORD=' "$RUNDIR/.env" && bad "admin password still in .env after first start" || ok "admin password stripped from .env after start"
JWT1=$(sed -n 's/^JWT_SECRET=//p' "$RUNDIR/.env")
[ -x "$TMP/bin-ai-panel" ] && bash -n "$TMP/bin-ai-panel" && ok "helper CLI installed" || bad "helper CLI not installed"
grep -q 'docker compose --project-directory '"$RUNDIR"' up -d' "$FAKE_DOCKER_LOG" && ok "compose up -d invoked" || bad "compose up not invoked"
run_installer >"$TMP/run2.out" 2>&1 && ok "re-run (upgrade/reconfigure) exits 0" || { bad "re-run"; cat "$TMP/run2.out"; }
[ "$(sed -n 's/^JWT_SECRET=//p' "$RUNDIR/.env")" = "$JWT1" ] && ok "re-run keeps JWT_SECRET" || bad "JWT_SECRET changed on re-run"
grep -q '^AI_PANEL_DOMAIN=example.com' "$RUNDIR/.env" && ok "re-run keeps domain" || bad "domain lost on re-run"
grep -q 'Password:  [A-Za-z0-9]\{20\}' "$TMP/run2.out" && bad "re-run printed a password" || ok "re-run prints no password"
# helper CLI control flow against the fake docker
CLI="$TMP/bin-ai-panel"
cli() { PATH="$FAKE:$PATH" bash "$CLI" "$@"; }
cli help >/dev/null 2>&1 && ok "cli help" || bad "cli help"
cli version 2>&1 | grep -q '9.9.9' && ok "cli version" || bad "cli version"
cli status >/dev/null 2>&1 && ok "cli status" || bad "cli status"
cli backup >"$TMP/bk.out" 2>&1 && ls "$RUNDIR"/backups/ai-panel-data-*.tar.gz >/dev/null 2>&1 && ok "cli backup writes archive" || { bad "cli backup"; cat "$TMP/bk.out"; }
BK=$(find "$RUNDIR/backups" -name "ai-panel-data-*.tar.gz" | head -n1)
cli restore "$BK" --yes >/dev/null 2>&1 && ok "cli restore --yes" || bad "cli restore"
cli restore /nonexistent.tgz --yes >/dev/null 2>&1 && bad "restore accepted a missing file" || ok "cli restore rejects missing file"
AI_PANEL_VERSION=v9.9.9 cli upgrade >"$TMP/up.out" 2>&1 && grep -q '^AI_PANEL_VERSION=v9.9.9' "$RUNDIR/.env" && ok "cli upgrade pins AI_PANEL_VERSION (rollback path)" || { bad "cli upgrade"; cat "$TMP/up.out"; }
grep -q 'docker compose --project-directory '"$RUNDIR"' pull' "$FAKE_DOCKER_LOG" && ok "cli upgrade pulls" || bad "cli upgrade pull"
cli passwd >/dev/null 2>&1 && grep -q 'admin-reset-password' "$FAKE_DOCKER_LOG" && ok "cli passwd calls gateway subcommand" || bad "cli passwd"
cli bogus >/dev/null 2>&1 && bad "cli accepted bogus subcommand" || ok "cli rejects unknown subcommand"

run_installer --uninstall >"$TMP/un2.out" 2>&1 && [ -d "$RUNDIR" ] && [ ! -e "$TMP/bin-ai-panel" ] && ok "uninstall keeps data dir, removes CLI" || bad "uninstall"
run_installer --uninstall --purge --yes >"$TMP/un3.out" 2>&1 && [ ! -e "$RUNDIR" ] && ok "uninstall --purge removes install dir" || bad "purge"
grep -q 'down -v' "$FAKE_DOCKER_LOG" && ok "purge runs compose down -v" || bad "purge did not drop volumes"

echo
echo "passed: $PASS  failed: $FAIL"
[ "$FAIL" = 0 ]
