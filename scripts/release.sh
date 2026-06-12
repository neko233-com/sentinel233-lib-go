#!/usr/bin/env sh
set -eu

VERSION="${1:-}"
if [ -z "$VERSION" ]; then
  echo "usage: scripts/release.sh v0.1.0" >&2
  exit 2
fi
case "$VERSION" in
  v[0-9]*.[0-9]*.[0-9]*) ;;
  *)
    echo "version must look like v0.1.0" >&2
    exit 2
    ;;
esac

./scripts/test.sh

if [ -n "$(git status --porcelain)" ]; then
  echo "working tree is dirty; commit changes before release" >&2
  git status --short
  exit 1
fi

git tag -a "$VERSION" -m "Release $VERSION"
git push origin HEAD:main
git push origin "$VERSION"
