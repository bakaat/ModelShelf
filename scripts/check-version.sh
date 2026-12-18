#!/bin/sh
# Keeps release versions aligned. The git tag vX.Y.Z is the source of truth
# for a release; web/package.json and the top CHANGELOG.md entry must match.
#
#   scripts/check-version.sh          package.json == top CHANGELOG version
#   scripts/check-version.sh v1.2.3   also: tag matches, and the entry is dated
set -eu

cd "$(dirname "$0")/.."

pkg=$(sed -n 's/^  "version": "\([^"]*\)".*/\1/p' web/package.json | head -n 1)
top=$(grep -m 1 '^## \[' CHANGELOG.md || true)
log=$(printf '%s\n' "$top" | sed -n 's/^## \[\([^]]*\)\].*/\1/p')

if [ -z "$pkg" ] || [ -z "$log" ]; then
  echo "check-version: cannot read web/package.json version or top CHANGELOG entry" >&2
  exit 1
fi
if [ "$pkg" != "$log" ]; then
  echo "check-version: web/package.json is $pkg but the top CHANGELOG entry is $log" >&2
  exit 1
fi

if [ $# -gt 0 ]; then
  tag=$1
  if [ "$tag" != "v$pkg" ]; then
    echo "check-version: tag $tag does not match version $pkg" >&2
    exit 1
  fi
  if ! printf '%s\n' "$top" | grep -Eq '[0-9]{4}-[0-9]{2}-[0-9]{2}'; then
    echo "check-version: CHANGELOG entry for $pkg has no release date: $top" >&2
    exit 1
  fi
fi

echo "check-version: $pkg"
