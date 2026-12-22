#!/bin/sh
# Prints the tag vX.Y.Z when the checked-out commit should be released: the
# top CHANGELOG.md entry is dated and origin has no such tag yet. Prints
# nothing when there is nothing to release, and fails when the entry is
# malformed, does not match web/package.json, or origin can't be asked.
set -eu

cd "$(dirname "$0")/.."

top=$(grep -m 1 '^## \[' CHANGELOG.md || true)
case "$top" in
  *" — Unreleased")
    echo "release-tag: top CHANGELOG entry is Unreleased, nothing to release" >&2
    exit 0
    ;;
esac

tag=v$(printf '%s\n' "$top" | sed -n 's/^## \[\([^]]*\)\].*/\1/p')
./scripts/check-version.sh "$tag" >&2

rc=0
git ls-remote --exit-code --tags origin "refs/tags/$tag" >/dev/null || rc=$?
case "$rc" in
  0) echo "release-tag: $tag is already released" >&2 ;;
  2) echo "$tag" ;; # no matching ref
  *) exit "$rc" ;;
esac
