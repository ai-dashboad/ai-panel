#!/usr/bin/env bash
# Build an offline install bundle for AI Panel (intranet / air-gapped servers).
#
#   scripts/make-offline-bundle.sh                       # newest VERSION, this machine's CPU architecture
#   scripts/make-offline-bundle.sh --arch amd64          # build for another architecture
#   scripts/make-offline-bundle.sh --version 0.7.1 --out dist/offline
#   scripts/make-offline-bundle.sh --image registry.corp/ai-panel   # from a private / mirrored registry
#
# Needs Docker and internet (or registry) access on THIS machine only. The output
#   <out>/ai-panel-offline-<version>-<arch>.tar.gz (+ .sha256)
# is copied to the isolated server and installed with:
#   tar xzf ai-panel-offline-*.tar.gz && sudo bash ai-panel-offline-*/install.sh --offline [--domain ... --cert ... --key ...]
# See docs/DEPLOY.md ("Offline / intranet install").
set -eu

cd "$(dirname "$0")/.."
VERSION=""; ARCH=""; IMAGE="ghcr.io/ai-dashboad/ai-panel"; CADDY="caddy:2-alpine"; OUT="dist/offline"

die() { printf 'ERROR: %s\n' "$*" >&2; exit 1; }
usage() { sed -n '2,13p' "$0" | sed 's/^# \{0,1\}//'; }

while [ $# -gt 0 ]; do
  case "$1" in
    --version) [ $# -ge 2 ] || die "--version needs a value"; VERSION="$2"; shift 2 ;;
    --arch)    [ $# -ge 2 ] || die "--arch needs a value"; ARCH="$2"; shift 2 ;;
    --image)   [ $# -ge 2 ] || die "--image needs a value"; IMAGE="$2"; shift 2 ;;
    --caddy)   [ $# -ge 2 ] || die "--caddy needs a value"; CADDY="$2"; shift 2 ;;
    --out)     [ $# -ge 2 ] || die "--out needs a value"; OUT="$2"; shift 2 ;;
    -h|--help) usage; exit 0 ;;
    *) usage >&2; die "unknown option: $1" ;;
  esac
done

if [ -z "$ARCH" ]; then
  case "$(uname -m)" in
    x86_64|amd64) ARCH=amd64 ;;
    aarch64|arm64) ARCH=arm64 ;;
    *) die "unsupported CPU architecture $(uname -m); pass --arch amd64|arm64" ;;
  esac
fi
case "$ARCH" in amd64|arm64) ;; *) die "--arch must be amd64 or arm64" ;; esac
[ -n "$VERSION" ] || VERSION=$(tr -d '[:space:]' < VERSION)
VERSION=${VERSION#v}
printf '%s' "$VERSION" | grep -Eq '^[0-9]+\.[0-9]+\.[0-9]+([-.][0-9A-Za-z.-]+)?$' || die "invalid version '$VERSION'"
printf '%s' "$IMAGE" | grep -Eq '^[a-z0-9][a-z0-9._/:-]*$' || die "invalid --image '$IMAGE'"
command -v docker >/dev/null 2>&1 || die "docker is required"

NAME="ai-panel-offline-$VERSION-$ARCH"
WORK=$(mktemp -d)
trap 'rm -rf "$WORK"' EXIT
mkdir -p "$WORK/$NAME" "$OUT"

echo "==> pulling $IMAGE:$VERSION and $CADDY for linux/$ARCH"
docker pull --platform "linux/$ARCH" "$IMAGE:$VERSION"
docker pull --platform "linux/$ARCH" "$CADDY"

echo "==> saving images"
# With the containerd image store, saving a multi-arch image that was pulled for one platform needs --platform
# (Docker 28+); older engines (classic store) do not know the flag and do not need it.
if ! docker save --platform "linux/$ARCH" -o "$WORK/$NAME/images.tar" "$IMAGE:$VERSION" "$CADDY" 2>/dev/null; then
  rm -f "$WORK/$NAME/images.tar"
  docker save -o "$WORK/$NAME/images.tar" "$IMAGE:$VERSION" "$CADDY"
fi
[ -s "$WORK/$NAME/images.tar" ] || die "docker save produced no output"

cp deploy/install.sh "$WORK/$NAME/install.sh"
chmod +x "$WORK/$NAME/install.sh"
cat >"$WORK/$NAME/bundle.env" <<EOF
BUNDLE_FORMAT=1
BUNDLE_VERSION=$VERSION
BUNDLE_ARCH=$ARCH
GATEWAY_IMAGE=$IMAGE
CADDY_IMAGE=$CADDY
EOF
cat >"$WORK/$NAME/README.txt" <<EOF
AI Panel $VERSION - offline install bundle ($ARCH)

Requirements on the server: Linux $ARCH, Docker Engine with the compose plugin (install it from your own
package mirror first), root or sudo. No internet access is needed.

  sudo bash install.sh --offline                       # HTTP on port 80
  sudo bash install.sh --offline --port 8080
  sudo bash install.sh --offline --domain panel.corp.example --cert server.crt --key server.key   # HTTPS with your own certificate

Upgrade: unpack a newer bundle and run  sudo bash install.sh --offline  again (data and secrets are kept; the data
is backed up first). Full guide: docs/DEPLOY.md, section "Offline / intranet install".
EOF

echo "==> checksums"
(
  cd "$WORK/$NAME"
  if command -v sha256sum >/dev/null 2>&1; then sha256sum images.tar install.sh bundle.env >SHA256SUMS
  else shasum -a 256 images.tar install.sh bundle.env >SHA256SUMS; fi
)

tar -C "$WORK" -czf "$OUT/$NAME.tar.gz" "$NAME"
(
  cd "$OUT"
  if command -v sha256sum >/dev/null 2>&1; then sha256sum "$NAME.tar.gz" >"$NAME.tar.gz.sha256"
  else shasum -a 256 "$NAME.tar.gz" >"$NAME.tar.gz.sha256"; fi
)
echo "==> done: $OUT/$NAME.tar.gz ($(du -h "$OUT/$NAME.tar.gz" | cut -f1))"
