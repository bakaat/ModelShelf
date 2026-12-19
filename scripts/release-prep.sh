#!/bin/sh
# Prepares a release: dates the top CHANGELOG entry (`## [X.Y.Z] — Unreleased`
# becomes today's date), checks it against web/package.json, and commits
# CHANGELOG.md alone. Then push and publish the GitHub Release vX.Y.Z.
#
#   scripts/release-prep.sh          (or: make release-prep)
set -eu

cd "$(dirname "$0")/.."

./scripts/check-version.sh >/dev/null
top=$(grep -m 1 '^## \[' CHANGELOG.md)
version=$(printf '%s\n' "$top" | sed -n 's/^## \[\([^]]*\)\].*/\1/p')

case "$top" in
  *" — Unreleased") ;;
  *)
    echo "release-prep: top CHANGELOG entry is not Unreleased: $top" >&2
    exit 1
    ;;
esac

today=$(date +%Y-%m-%d)
tmp=$(mktemp)
awk -v d="$today" '
  !done && /^## \[/ { sub(/ — Unreleased$/, " — " d); done = 1 }
  { print }
' CHANGELOG.md >"$tmp"
cat "$tmp" >CHANGELOG.md
rm -f "$tmp"

./scripts/check-version.sh "v$version"
git commit -m "docs: date the $version changelog entry" -- CHANGELOG.md

echo "release-prep: next, push and publish the GitHub Release v$version on main"
