#!/usr/bin/env bash
# Create and push a release tag. The tag triggers .github/workflows/release.yml
# (tests -> multi-arch GHCR image -> GitHub Release with install.sh attached).
#
#   scripts/release.sh 0.2.0            # or: make release VERSION=0.2.0
#   DRY_RUN=1 scripts/release.sh 0.2.0  # validate only
set -euo pipefail

VERSION="${1:-${VERSION:-}}"
VERSION="${VERSION#v}"
DRY_RUN="${DRY_RUN:-0}"
REMOTE="${REMOTE:-origin}"
BRANCH="${RELEASE_BRANCH:-main}"

die() { echo "release: $*" >&2; exit 1; }

[ -n "$VERSION" ] || die "usage: scripts/release.sh <x.y.z>   (or make release VERSION=x.y.z)"
printf '%s' "$VERSION" | grep -Eq '^[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$' \
  || die "'$VERSION' is not semver (expected MAJOR.MINOR.PATCH[-prerelease])"
TAG="v$VERSION"

cd "$(git rev-parse --show-toplevel)"

[ -z "$(git status --porcelain)" ] || { git status --short >&2; die "working tree is not clean — commit or stash first"; }

current=$(git rev-parse --abbrev-ref HEAD)
[ "$current" = "$BRANCH" ] || die "on branch '$current', releases are cut from '$BRANCH' (override with RELEASE_BRANCH=...)"

git fetch --quiet "$REMOTE" "$BRANCH" --tags
[ "$(git rev-parse HEAD)" = "$(git rev-parse "$REMOTE/$BRANCH")" ] \
  || die "local $BRANCH differs from $REMOTE/$BRANCH — push or pull first"

[ "$(tr -d '[:space:]' < VERSION 2>/dev/null)" = "$VERSION" ] \
  || die "VERSION file is '$(tr -d '[:space:]' < VERSION 2>/dev/null)' but releasing $VERSION — run: echo $VERSION > VERSION && git commit -am 'chore: release $VERSION' && git push"

git rev-parse -q --verify "refs/tags/$TAG" >/dev/null && die "tag $TAG already exists"

grep -Eq "^## \[$VERSION\]" CHANGELOG.md \
  || die "CHANGELOG.md has no '## [$VERSION]' section — move entries from [Unreleased] first"

# Highest existing semver tag must be lower than the new one.
latest=$(git tag -l 'v[0-9]*' | grep -Ev -- '-' | sed 's/^v//' | sort -t. -k1,1n -k2,2n -k3,3n | tail -n 1 || true)
if [ -n "$latest" ] && ! printf '%s' "$VERSION" | grep -q -- '-'; then
  top=$(printf '%s\n%s\n' "$latest" "$VERSION" | sort -t. -k1,1n -k2,2n -k3,3n | tail -n 1)
  [ "$top" = "$VERSION" ] && [ "$latest" != "$VERSION" ] || die "$VERSION is not newer than existing release $latest"
fi

echo "release: ready to tag $TAG at $(git rev-parse --short HEAD) and push to $REMOTE"
if [ "$DRY_RUN" = 1 ]; then echo "release: DRY_RUN=1 — nothing tagged"; exit 0; fi

git tag -a "$TAG" -m "AI Panel $TAG"
git push "$REMOTE" "$TAG"
echo "release: pushed $TAG — watch https://github.com/ai-dashboad/ai-panel/actions"
