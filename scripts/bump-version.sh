#!/usr/bin/env bash
# Prepare a release commit: move CHANGELOG [Unreleased] into a dated [x.y.z] section and write VERSION.
# Pushing that commit to main is the release: .github/workflows/auto-release.yml tags it and publishes.
#
#   scripts/bump-version.sh patch|minor|major     # computed from the current VERSION
#   scripts/bump-version.sh 0.6.0                 # explicit
#   git commit -am "release: 0.6.0" && git push   # <- this publishes
set -euo pipefail

cd "$(git rev-parse --show-toplevel)"
arg="${1:-}"
[ -n "$arg" ] || { echo "usage: scripts/bump-version.sh patch|minor|major|x.y.z" >&2; exit 2; }

cur="$(tr -d '[:space:]' < VERSION)"
printf '%s' "$cur" | grep -Eq '^[0-9]+\.[0-9]+\.[0-9]+$' || { echo "bump: current VERSION '$cur' is not x.y.z" >&2; exit 1; }
IFS=. read -r MA MI PA <<<"$cur"
case "$arg" in
  patch) new="$MA.$MI.$((PA + 1))" ;;
  minor) new="$MA.$((MI + 1)).0" ;;
  major) new="$((MA + 1)).0.0" ;;
  *)     new="${arg#v}" ;;
esac
printf '%s' "$new" | grep -Eq '^[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$' || { echo "bump: '$new' is not semver" >&2; exit 1; }
git rev-parse -q --verify "refs/tags/v$new" >/dev/null && { echo "bump: tag v$new already exists" >&2; exit 1; }
grep -Eq "^## \[$new\]" CHANGELOG.md && { echo "bump: CHANGELOG already has [$new]" >&2; exit 1; }

python3 - "$new" <<'PY'
import re, sys, datetime
new = sys.argv[1]
src = open("CHANGELOG.md", encoding="utf-8").read()
m = re.search(r"^## \[Unreleased\]\s*\n(.*?)(?=^## \[)", src, re.S | re.M)
if not m:
    sys.exit("bump: CHANGELOG.md has no '## [Unreleased]' section followed by a release section")
body = m.group(1).strip("\n")
if not body.strip() or re.fullmatch(r"(### \w+\s*\n- _Nothing yet\._\s*)", body.strip() + "\n"):
    sys.exit("bump: [Unreleased] is empty - write the user-facing changes first")
today = datetime.date.today().isoformat()
fresh = "## [Unreleased]\n\n### Added\n- _Nothing yet._\n\n"
out = src[:m.start()] + fresh + f"## [{new}] - {today}\n\n{body}\n\n" + src[m.end():]
open("CHANGELOG.md", "w", encoding="utf-8").write(out)
PY
printf '%s\n' "$new" > VERSION
echo "bump: $cur -> $new (CHANGELOG + VERSION updated). Review, then:"
echo "  git add VERSION CHANGELOG.md && git commit -m 'release: $new' && git push origin main"
