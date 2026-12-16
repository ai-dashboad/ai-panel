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

gen_variant() { # gen_variant <dir> <domain> <updater 0|1> <email>
  local dir=$1
  mkdir -p "$dir"
  DOMAIN=$2; UPDATER=$3; EMAIL=${4:-}
  INSTALL_DIR=$dir; INSTALL_DIR_SET=1
  ENV_FILE="$dir/.env"; COMPOSE_FILE="$dir/docker-compose.yml"; CADDY_FILE="$dir/Caddyfile"
  IMAGE=$DEFAULT_IMAGE; CHANNEL=latest; AI_PANEL_VERSION_TAG=latest; HTTP_PORT=8080
  JWT_SECRET=$(rand_alnum 64); ADMIN_PASSWORD=$(rand_alnum 20); UPD_TOKEN=$(rand_alnum 40)
  UPDATER_IMAGE="${DEFAULT_IMAGE}-updater"
  UPDATE_INTERVAL=21600; UPDATE_CHECK=1; DEMO_SEED=0; DEMO_CHAT=0
  gen_env >"$dir/.env"; gen_compose >"$dir/docker-compose.yml"; gen_caddyfile >"$dir/Caddyfile"
}

echo "== generators"
s1=$(rand_alnum 32); s2=$(rand_alnum 32)
[ "${#s1}" = 32 ] && [ "$s1" != "$s2" ] && ok "rand_alnum 32 chars, non-repeating" || bad "rand_alnum"
printf '%s' "$s1" | grep -Eq '^[A-Za-z0-9]{32}$' && ok "rand_alnum is shell/.env-safe" || bad "rand_alnum charset"

gen_variant "$TMP/full" example.com 1 me@x.com
gen_variant "$TMP/nodomain" "" 1 ""
gen_variant "$TMP/nowt" example.com 0 ""     # --no-updater
gen_variant "$TMP/plain-nowt" "" 0 ""

grep -q '^email me@x.com' <(sed 's/^[[:space:]]*//' "$TMP/full/Caddyfile") && ok "Caddyfile has ACME email" || bad "Caddyfile email"
grep -q '^example.com {' "$TMP/full/Caddyfile" && ok "Caddyfile domain site" || bad "Caddyfile domain site"
grep -q '^:80 {' "$TMP/nodomain/Caddyfile" && grep -q auto_https "$TMP/nodomain/Caddyfile" && ok "Caddyfile plain-HTTP mode" || bad "Caddyfile plain"
grep -q '443' "$TMP/nodomain/docker-compose.yml" && bad "no-domain compose must not publish 443" || ok "no-domain compose publishes only HTTP"
grep -q '^  updater:' "$TMP/nowt/docker-compose.yml" && bad "--no-updater still has the updater service" || ok "--no-updater omits the updater service"
grep -q 'wtapi' "$TMP/nowt/docker-compose.yml" && bad "--no-updater still has wtapi network" || ok "--no-updater omits wtapi network"
grep -q 'updater_data' "$TMP/nowt/docker-compose.yml" && bad "--no-updater still declares the updater volume" || ok "--no-updater omits the updater volume"
grep -q 'AI_PANEL_UPDATER_URL=' "$TMP/nowt/.env" && bad ".env has updater URL without updater" || ok ".env omits updater URL when disabled"
grep -qi 'watchtower' "$TMP/full/docker-compose.yml" "$TMP/full/.env" && bad "generated files still reference watchtower" || ok "no Watchtower left in generated compose/.env"
grep -q '^AI_PANEL_UPDATER_URL=http://updater:8080$' "$TMP/full/.env" && grep -Eq '^AI_PANEL_UPDATER_TOKEN=[A-Za-z0-9]{40}$' "$TMP/full/.env" && ok ".env carries updater URL + 40-char token" || bad ".env updater settings"
grep -q "^AI_PANEL_INSTALL_DIR=$TMP/full\$" "$TMP/full/.env" && ok ".env records the install dir (same-path mount)" || bad "AI_PANEL_INSTALL_DIR"
grep -q '^AI_PANEL_UPDATER_IMAGE=ghcr.io/ai-dashboad/ai-panel-updater$' "$TMP/full/.env" && ok "updater image defaults to <image>-updater" || bad "updater image default"
grep -Eq '^AI_PANEL_DEMO_SEED=0$' "$TMP/full/.env" && grep -Eq '^AI_PANEL_DEMO_CHAT=0$' "$TMP/full/.env" && ok "demo disabled by default" || bad "demo defaults"
grep -q 'stop_grace_period: 45s' "$TMP/full/docker-compose.yml" && ok "gateway has a stream-drain stop_grace_period" || bad "gateway stop_grace_period"
# shellcheck disable=SC2016  # literal ${...} is the thing being matched
grep -q '/var/run/docker.sock:/var/run/docker.sock' "$TMP/full/docker-compose.yml" && grep -qF '${AI_PANEL_INSTALL_DIR}:${AI_PANEL_INSTALL_DIR}' "$TMP/full/docker-compose.yml" && ok "updater mounts docker.sock and the install dir at the same path" || bad "updater mounts"
if grep -q '"8080:8080"' "$TMP/full/docker-compose.yml" || grep -Eq '^\s+ports:' <(awk '/^  updater:/{f=1} f' "$TMP/full/docker-compose.yml"); then
  bad "gateway/updater must not publish ports"
else ok "gateway and updater publish no host ports"; fi
awk '/^  updater:/{f=1} /^  [a-z]+:/{if($1!="updater:")f=0} f' "$TMP/full/docker-compose.yml" | grep -q 'edge' && bad "updater must not join the edge network" || ok "updater is only on the internal wtapi network"
grep -A3 '^  wtapi:' "$TMP/full/docker-compose.yml" | grep -q 'internal: true' && ok "wtapi is internal: true" || bad "wtapi not internal"

REF=deploy/docker-compose.install.yml
if [ "${1:-}" = "--update-reference" ]; then cp "$TMP/full/docker-compose.yml" "$REF"; echo "updated $REF"; fi
if diff -q "$TMP/full/docker-compose.yml" "$REF" >/dev/null 2>&1; then ok "deploy/docker-compose.install.yml matches generator"; else bad "reference compose drifted (run: deploy/test-install.sh --update-reference)"; fi

echo "== compose validation"
if have docker && docker compose version >/dev/null 2>&1; then
  for v in full nodomain nowt plain-nowt; do
    if (cd "$TMP/$v" && docker compose --env-file .env config -q) 2>"$TMP/err"; then ok "docker compose config ($v)"; else bad "docker compose config ($v): $(cat "$TMP/err")"; fi
  done
  # the updater token must be required when the updater is enabled
  grep -v '^AI_PANEL_UPDATER_TOKEN=' "$TMP/full/.env" >"$TMP/full/.env.notoken"
  if (cd "$TMP/full" && docker compose --env-file .env.notoken config -q) >/dev/null 2>&1; then bad "missing updater token should fail compose"; else ok "compose refuses to start the updater without a token"; fi
  # updater image override resolves as documented; the updater tag is decoupled from a pinned gateway version
  uimg=$(cd "$TMP/full" && AI_PANEL_UPDATER_IMAGE=registry.example/x/upd AI_PANEL_VERSION=1.2.3 docker compose --env-file .env config 2>/dev/null | sed -n 's/^    image: \(.*upd.*\)$/\1/p')
  [ "$uimg" = "registry.example/x/upd:latest" ] && ok "updater image: override + stays on :latest when the gateway is pinned" || bad "updater image resolution ($uimg)"
  uimg=$(cd "$TMP/full" && AI_PANEL_UPDATER_TAG=0.9.0 AI_PANEL_VERSION=1.2.3 docker compose --env-file .env config 2>/dev/null | sed -n 's/^    image: \(.*updater.*\)$/\1/p')
  case "$uimg" in *:0.9.0) ok "AI_PANEL_UPDATER_TAG pins the updater tag";; *) bad "updater tag override ($uimg)";; esac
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
check "make-offline-bundle.sh bash -n" bash -n scripts/make-offline-bundle.sh
if have shellcheck; then
  check "install.sh shellcheck" shellcheck -x deploy/install.sh
  check "entrypoint.sh shellcheck" shellcheck deploy/docker/entrypoint.sh
  check "make-offline-bundle.sh shellcheck" shellcheck scripts/make-offline-bundle.sh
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
printf 'JWT_SECRET=keepme123\nWATCHTOWER_HTTP_API_TOKEN=tok999\nWATCHTOWER_HTTP_API_URL=http://watchtower:8080/v1/update\nAI_PANEL_WATCHTOWER=1\nAI_PANEL_DOMAIN=old.example.com\nMY_CUSTOM=hello\nAI_PANEL_UPDATE_INTERVAL=3600\n' >"$MERGE/.env"
printf 'services:\n  gateway:\n    image: x\n  watchtower:\n    image: nickfedor/watchtower:latest\n' >"$MERGE/docker-compose.yml"   # a Watchtower-era install
(
  DOMAIN=""; EMAIL=""; INSTALL_DIR="$MERGE"; CHANNEL=""; PIN_VERSION=""; HTTP_PORT=""; UPDATER=""; IMAGE=""
  INSTALL_DIR_SET=1; ENV_FILE="$MERGE/.env"; COMPOSE_FILE="$MERGE/docker-compose.yml"; CADDY_FILE="$MERGE/Caddyfile"
  unset AI_PANEL_VERSION AI_PANEL_UPDATER_IMAGE || true
  resolve_config
  [ "$JWT_SECRET" = keepme123 ] && [ "$UPD_TOKEN" = tok999 ] && [ "$DOMAIN" = old.example.com ] || exit 1
  [ "$MIGRATING_WATCHTOWER" = 1 ] && [ "$UPDATER" = 1 ] || exit 6              # Watchtower install detected, updater on
  [ "$UPDATER_IMAGE" = "${DEFAULT_IMAGE}-updater" ] || exit 7
  [ -z "$ADMIN_PASSWORD" ] && [ "$ADMIN_PASSWORD_NEW" = 0 ] || exit 2   # existing install: no new admin password
  [ "$UPDATE_INTERVAL" = 3600 ] || exit 3
  gen_env >"$MERGE/.env.new"
  grep -q '^MY_CUSTOM=hello' "$MERGE/.env.new" || exit 4
  grep -q '^JWT_SECRET=keepme123' "$MERGE/.env.new" || exit 5
  grep -q '^AI_PANEL_UPDATER_TOKEN=tok999$' "$MERGE/.env.new" || exit 8        # legacy Watchtower token carried over
  grep -q '^AI_PANEL_UPDATER_URL=http://updater:8080$' "$MERGE/.env.new" || exit 9
  grep -q 'WATCHTOWER' "$MERGE/.env.new" && exit 10                           # legacy keys dropped
  exit 0
) && ok "re-run keeps secrets, domain, interval and custom env keys; Watchtower .env migrates to the updater (token kept)" || bad "env merge (exit $?)"

# explicit "disabled" survives the migration; new token wins over a legacy one; image overrides
(
  printf 'JWT_SECRET=k\nAI_PANEL_WATCHTOWER=0\nAI_PANEL_UPDATER_TOKEN=newtoken0123456789abc\nWATCHTOWER_HTTP_API_TOKEN=old\n' >"$MERGE/.env2"
  DOMAIN=""; EMAIL=""; INSTALL_DIR="$MERGE"; CHANNEL=""; PIN_VERSION=""; HTTP_PORT=""; UPDATER=""; IMAGE=""
  INSTALL_DIR_SET=1; ENV_FILE="$MERGE/.env2"; COMPOSE_FILE="$MERGE/none.yml"
  unset AI_PANEL_VERSION AI_PANEL_UPDATER_IMAGE || true
  resolve_config
  [ "$UPDATER" = 0 ] && [ "$UPD_TOKEN" = newtoken0123456789abc ] && [ "$MIGRATING_WATCHTOWER" = 0 ] || exit 1
  UPDATER=""; IMAGE="localhost:5055/ai-panel"; resolve_config
  [ "$UPDATER_IMAGE" = "localhost:5055/ai-panel-updater" ] || exit 2
  UPDATER=""; IMAGE=""; AI_PANEL_UPDATER_IMAGE="reg.example/custom-upd" resolve_config
  [ "$UPDATER_IMAGE" = "reg.example/custom-upd" ] || exit 3
) && ok "AI_PANEL_WATCHTOWER=0 stays disabled; new token beats legacy; updater image derivation/override" || bad "updater config resolution (exit $?)"

# explicit --version pin and channel handling
(
  DOMAIN=""; EMAIL=""; INSTALL_DIR="$MERGE"; CHANNEL=""; PIN_VERSION="v0.2.0"; HTTP_PORT=""; UPDATER=""; IMAGE=""
  INSTALL_DIR_SET=1; ENV_FILE="$MERGE/.env"
  unset AI_PANEL_VERSION || true
  resolve_config
  [ "$AI_PANEL_VERSION_TAG" = v0.2.0 ]
) && ok "--version pins the image tag" || bad "--version pin"

(
  DOMAIN="x.com"; EMAIL=""; INSTALL_DIR="$MERGE"; CHANNEL=""; PIN_VERSION=""; HTTP_PORT="8080"; UPDATER=""; IMAGE=""
  INSTALL_DIR_SET=1; ENV_FILE="$TMP/none/.env"
  resolve_config
  [ "$HTTP_PORT" = 80 ] && [ "$ADMIN_PASSWORD_NEW" = 1 ] && [ "${#ADMIN_PASSWORD}" = 20 ] && [ "${#JWT_SECRET}" = 64 ] \
    && [ "${#SECRET_KEY}" = 64 ] && [ "$PUBLIC_URL" = "https://x.com" ]
) 2>/dev/null && ok "fresh install: generated secrets; --port ignored with --domain" || bad "fresh install resolve"

echo "== dry-run end-to-end"
DR="$TMP/dry"
if env -u AI_PANEL_INSTALL_SOURCED bash deploy/install.sh --dry-run --domain example.com --email me@x.com --dir "$DR" >"$TMP/dry.out" 2>&1; then ok "install --dry-run exits 0"; else bad "install --dry-run"; cat "$TMP/dry.out"; fi
[ ! -e "$DR" ] && ok "dry-run created nothing" || bad "dry-run wrote to disk"
grep -q 'would write' "$TMP/dry.out" && grep -q 'docker-compose.yml' "$TMP/dry.out" && ok "dry-run lists planned writes" || bad "dry-run output"
grep -Eq 'JWT_SECRET=[A-Za-z0-9]{20,}' "$TMP/dry.out" && bad "dry-run leaked a secret" || ok "dry-run masks secrets"
env -u AI_PANEL_INSTALL_SOURCED bash deploy/install.sh --dry-run --uninstall --purge --dir "$DR" >"$TMP/un.out" 2>&1 && ok "uninstall --dry-run exits 0" || bad "uninstall dry-run"
for f in --no-updater --no-watchtower; do
  env -u AI_PANEL_INSTALL_SOURCED bash deploy/install.sh --dry-run --domain example.com --dir "$TMP/dry2" $f >"$TMP/dry2.out" 2>&1 && ! grep -q '^      | *updater:' "$TMP/dry2.out" && ok "install $f (dry-run): no updater" || bad "install $f dry-run"
done
env -u AI_PANEL_INSTALL_SOURCED bash deploy/install.sh --dry-run --domain example.com --dir "$TMP/dry3" >"$TMP/dry3.out" 2>&1 && grep -q '^      | *updater:' "$TMP/dry3.out" && ok "install (dry-run) plans the updater service" || bad "install dry-run updater"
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
cli update-status >/dev/null 2>&1 && grep -q 'ai-panel-updater status' "$FAKE_DOCKER_LOG" && ok "cli update-status asks the updater container" || bad "cli update-status"
grep -q 'compose --project-directory '"$RUNDIR"' pull gateway caddy' "$FAKE_DOCKER_LOG" && ok "cli upgrade pulls gateway + caddy" || bad "cli upgrade pull services"
cli bogus >/dev/null 2>&1 && bad "cli accepted bogus subcommand" || ok "cli rejects unknown subcommand"

run_installer --uninstall >"$TMP/un2.out" 2>&1 && [ -d "$RUNDIR" ] && [ ! -e "$TMP/bin-ai-panel" ] && ok "uninstall keeps data dir, removes CLI" || bad "uninstall"
run_installer --uninstall --purge --yes >"$TMP/un3.out" 2>&1 && [ ! -e "$RUNDIR" ] && ok "uninstall --purge removes install dir" || bad "purge"
grep -q 'down -v' "$FAKE_DOCKER_LOG" && ok "purge runs compose down -v" || bad "purge did not drop volumes"

echo "== offline / intranet install"
# generators: own certificate
gen_variant "$TMP/tls" panel.corp.example 0 ""
(
  TLS_CUSTOM=1; DOMAIN=panel.corp.example; UPDATER=0
  gen_caddyfile >"$TMP/tls/Caddyfile"; gen_compose >"$TMP/tls/docker-compose.yml"
  grep -q 'tls /certs/server.crt /certs/server.key' "$TMP/tls/Caddyfile" || exit 1
  grep -q './certs:/certs:ro' "$TMP/tls/docker-compose.yml" || exit 2
  DOMAIN=""; gen_caddyfile >"$TMP/tls/Caddyfile.plain"; gen_compose >"$TMP/tls/compose.plain"
  grep -q 'tls ' "$TMP/tls/Caddyfile.plain" && exit 3
  grep -q '/certs' "$TMP/tls/compose.plain" && exit 4
  exit 0
) && ok "own-certificate mode mounts /certs and sets Caddy 'tls' (only with a domain)" || bad "tls generators (exit $?)"
grep -q 'tls ' "$TMP/full/Caddyfile" && bad "default Caddyfile must use ACME, not a fixed certificate" || ok "default Caddyfile still uses automatic HTTPS"
if have docker && docker compose version >/dev/null 2>&1; then
  (cd "$TMP/tls" && docker compose --env-file .env -f docker-compose.yml config -q) 2>"$TMP/err" && ok "docker compose config (own certificate)" || bad "docker compose config (own certificate): $(cat "$TMP/err")"
fi

# a fake bundle
mk_bundle() { # mk_bundle <dir> <version> <arch>
  local d=$1
  mkdir -p "$d"
  printf 'fake-images-%s' "$2" >"$d/images.tar"
  printf 'BUNDLE_FORMAT=1\nBUNDLE_VERSION=%s\nBUNDLE_ARCH=%s\nGATEWAY_IMAGE=ghcr.io/ai-dashboad/ai-panel\nCADDY_IMAGE=caddy:2-alpine\n' "$2" "$3" >"$d/bundle.env"
  cp deploy/install.sh "$d/install.sh"
  ( cd "$d" && if have sha256sum; then sha256sum images.tar install.sh bundle.env; else shasum -a 256 images.tar install.sh bundle.env; fi >SHA256SUMS )
}
case "$(uname -m)" in x86_64|amd64) HOSTARCH=amd64; OTHERARCH=arm64 ;; *) HOSTARCH=arm64; OTHERARCH=amd64 ;; esac
mk_bundle "$TMP/b071" 0.7.1 "$HOSTARCH"
mk_bundle "$TMP/b072" 0.7.2 "$HOSTARCH"
mk_bundle "$TMP/bwrong" 0.7.1 "$OTHERARCH"
tar -C "$TMP" -czf "$TMP/b071.tar.gz" b071

# any attempt to reach the internet shows up here (curl is what the installer uses for Docker + GitHub)
cat >"$FAKE/curl" <<'SHIM'
#!/bin/sh
echo "curl $*" >>"${FAKE_CURL_LOG:?}"
exit 22
SHIM
chmod +x "$FAKE/curl"
export FAKE_CURL_LOG="$TMP/curl.log"; : >"$FAKE_CURL_LOG"
OFFDIR="$TMP/off"; OFFCLI="$TMP/bin-off"
off_installer() { PATH="$FAKE:$PATH" AI_PANEL_INSTALL_NO_SUDO=1 AI_PANEL_CLI_PATH="$OFFCLI" env -u AI_PANEL_INSTALL_SOURCED bash "$1/install.sh" --dir "$OFFDIR" "${@:2}"; }
: >"$FAKE_DOCKER_LOG"
if off_installer "$TMP/b071" --offline >"$TMP/off1.out" 2>&1; then ok "offline install from an unpacked bundle exits 0"; else bad "offline install"; cat "$TMP/off1.out"; fi
grep -q 'docker load -i '"$TMP"'/b071/images.tar' "$FAKE_DOCKER_LOG" && ok "offline: images loaded from the bundle" || bad "offline: docker load missing"
grep -Eq 'compose .* pull( |$)' "$FAKE_DOCKER_LOG" && bad "offline must never pull" || ok "offline: no 'docker compose pull'"
grep -q 'up -d --remove-orphans --pull never' "$FAKE_DOCKER_LOG" && ok "offline: compose up uses --pull never" || bad "offline: --pull never missing"
[ ! -s "$FAKE_CURL_LOG" ] && ok "offline: the installer made no network request" || { bad "offline: installer called curl: $(cat "$FAKE_CURL_LOG")"; }
grep -q '^AI_PANEL_OFFLINE=1$' "$OFFDIR/.env" && grep -q '^AI_PANEL_VERSION=0.7.1$' "$OFFDIR/.env" && ok "offline: .env pins the bundle version and records offline mode" || bad "offline .env"
grep -q '^AI_PANEL_UPDATE_CHECK=0$' "$OFFDIR/.env" && grep -q '^AI_PANEL_UPDATER=0$' "$OFFDIR/.env" && ok "offline: GitHub update check and updater are off" || bad "offline update settings"
grep -q '^  updater:' "$OFFDIR/docker-compose.yml" && bad "offline compose still has the updater" || ok "offline: no updater service"
bash -n "$OFFCLI" && ok "offline: helper CLI installed" || bad "offline: CLI"

# the same install via the .tar.gz
: >"$FAKE_DOCKER_LOG"
rm -rf "$OFFDIR" "$OFFCLI"
off_installer "$TMP/b071" --bundle "$TMP/b071.tar.gz" >"$TMP/off1b.out" 2>&1 && grep -q 'docker load -i ' "$FAKE_DOCKER_LOG" && ok "offline: --bundle <tar.gz> is unpacked and loaded" || { bad "offline --bundle tar.gz"; cat "$TMP/off1b.out"; }

# upgrade by a newer bundle: data is backed up first, version moves, secrets stay
JWT_OFF=$(sed -n 's/^JWT_SECRET=//p' "$OFFDIR/.env")
: >"$FAKE_DOCKER_LOG"; rm -f "$OFFDIR"/backups/*.tar.gz
off_installer "$TMP/b072" --offline >"$TMP/off2.out" 2>&1 && ok "offline upgrade with a newer bundle exits 0" || { bad "offline upgrade"; cat "$TMP/off2.out"; }
ls "$OFFDIR"/backups/ai-panel-data-*.tar.gz >/dev/null 2>&1 && ok "offline upgrade backs up the data first" || bad "offline upgrade: no backup"
grep -q '^AI_PANEL_VERSION=0.7.2$' "$OFFDIR/.env" && [ "$(sed -n 's/^JWT_SECRET=//p' "$OFFDIR/.env")" = "$JWT_OFF" ] && ok "offline upgrade moves the version, keeps secrets" || bad "offline upgrade .env"
# reconfigure without a bundle (keeps offline + version)
: >"$FAKE_DOCKER_LOG"
off_installer "$TMP/b072" --offline --bundle "$TMP/nonexistent" >/dev/null 2>&1 && bad "missing --bundle path accepted" || ok "offline: a missing bundle path is rejected"
PATH="$FAKE:$PATH" AI_PANEL_INSTALL_NO_SUDO=1 AI_PANEL_CLI_PATH="$OFFCLI" env -u AI_PANEL_INSTALL_SOURCED bash deploy/install.sh --dir "$OFFDIR" --port 8081 >"$TMP/off3.out" 2>&1 \
  && grep -q '^AI_PANEL_OFFLINE=1$' "$OFFDIR/.env" && grep -q '^AI_PANEL_VERSION=0.7.2$' "$OFFDIR/.env" && grep -q '^AI_PANEL_HTTP_PORT=8081$' "$OFFDIR/.env" \
  && ! grep -Eq 'compose .* pull( |$)' "$FAKE_DOCKER_LOG" && ok "an offline install stays offline when re-run without flags (no pull, version kept)" || { bad "offline re-run"; cat "$TMP/off3.out"; }
PATH="$FAKE:$PATH" bash "$OFFCLI" upgrade >"$TMP/off-up.out" 2>&1 && bad "cli upgrade must refuse on an offline install" || { grep -q 'offline' "$TMP/off-up.out" && ok "cli upgrade explains the offline upgrade path"; }
PATH="$FAKE:$PATH" AI_PANEL_INSTALL_NO_SUDO=1 AI_PANEL_CLI_PATH="$OFFCLI" env -u AI_PANEL_INSTALL_SOURCED bash deploy/install.sh --dir "$OFFDIR" --online --version v0.7.2 >"$TMP/off4.out" 2>&1 \
  && ! grep -q '^AI_PANEL_OFFLINE' "$OFFDIR/.env" && grep -Eq 'compose .* pull( |$)' "$FAKE_DOCKER_LOG" && ok "--online switches back to registry pulls" || { bad "--online"; cat "$TMP/off4.out"; }

# rejections
rm -rf "$OFFDIR"
expect_fail "offline: wrong CPU architecture bundle rejected" off_installer "$TMP/bwrong" --offline
printf 'tampered' >>"$TMP/b071/images.tar"
expect_fail "offline: corrupted bundle (checksum) rejected" off_installer "$TMP/b071" --offline
expect_fail "offline: fresh install with no bundle rejected" env -u AI_PANEL_INSTALL_SOURCED PATH="$FAKE:$PATH" AI_PANEL_INSTALL_NO_SUDO=1 AI_PANEL_CLI_PATH="$OFFCLI" bash deploy/install.sh --dir "$OFFDIR" --offline
expect_fail "offline: --domain without a certificate rejected (no Let's Encrypt offline)" off_installer "$TMP/b072" --offline --domain panel.corp.example
expect_fail "offline: --version different from the bundle rejected" off_installer "$TMP/b072" --offline --version 9.9.9
expect_fail "--cert without --key rejected" env -u AI_PANEL_INSTALL_SOURCED bash deploy/install.sh --dry-run --domain a.example.com --cert /etc/hostname
expect_fail "--cert without --domain rejected" env -u AI_PANEL_INSTALL_SOURCED bash deploy/install.sh --dry-run --cert /etc/hostname --key /etc/hostname
[ ! -s "$FAKE_CURL_LOG" ] && ok "offline rejections made no network request either" || bad "curl used: $(cat "$FAKE_CURL_LOG")"

# own certificate offline
if have openssl; then
  openssl req -x509 -newkey rsa:2048 -nodes -keyout "$TMP/s.key" -out "$TMP/s.crt" -days 2 -subj "/CN=panel.corp.example" >/dev/null 2>&1
  rm -rf "$OFFDIR"
  if off_installer "$TMP/b072" --offline --domain panel.corp.example --cert "$TMP/s.crt" --key "$TMP/s.key" >"$TMP/off5.out" 2>&1; then ok "offline + own certificate installs"; else bad "offline + cert"; cat "$TMP/off5.out"; fi
  [ -f "$OFFDIR/certs/server.crt" ] && [ "$(stat -c %a "$OFFDIR/certs/server.key" 2>/dev/null || stat -f %Lp "$OFFDIR/certs/server.key")" = 600 ] && ok "certificate copied, private key is mode 600" || bad "certificate files"
  grep -q 'tls /certs/server.crt /certs/server.key' "$OFFDIR/Caddyfile" && grep -q './certs:/certs:ro' "$OFFDIR/docker-compose.yml" && ok "Caddyfile + compose use the supplied certificate" || bad "cert wiring"
  grep -q 'restart caddy' "$FAKE_DOCKER_LOG" && ok "installing a certificate restarts Caddy to load it" || bad "caddy restart"
  PATH="$FAKE:$PATH" AI_PANEL_INSTALL_NO_SUDO=1 AI_PANEL_CLI_PATH="$OFFCLI" env -u AI_PANEL_INSTALL_SOURCED bash deploy/install.sh --dir "$OFFDIR" >/dev/null 2>&1 \
    && grep -q 'tls /certs/server.crt' "$OFFDIR/Caddyfile" && ok "re-run keeps serving the installed certificate" || bad "cert lost on re-run"
  printf 'not a cert' >"$TMP/bad.crt"
  expect_fail "garbage --cert rejected" env -u AI_PANEL_INSTALL_SOURCED bash deploy/install.sh --dry-run --domain a.example.com --cert "$TMP/bad.crt" --key "$TMP/s.key"
fi
env -u AI_PANEL_INSTALL_SOURCED bash deploy/install.sh --dry-run --offline --bundle "$TMP/b072" --dir "$TMP/dry-off" >"$TMP/dry-off.out" 2>&1 && grep -q 'docker load' "$TMP/dry-off.out" && [ ! -e "$TMP/dry-off" ] && ok "offline --dry-run plans the load and changes nothing" || { bad "offline dry-run"; cat "$TMP/dry-off.out"; }

echo
echo "passed: $PASS  failed: $FAIL"
[ "$FAIL" = 0 ]
