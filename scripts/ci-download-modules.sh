#!/bin/sh
# Fills the module cache with what the tests read: the fixture apps' modules, every listed release
# of chi, echo, gin and mux, and the modules of each grpc release the fixtures pin.
# The tests run go with GOPROXY=off, so the cache must hold them first. Run it with a GOPROXY that can fetch.
set -eu
root=$(cd "$(dirname "$0")/.." && pwd)
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
n=0
for mod in "$root"/cmd/otherlode-go/testdata/chi1/*/go.mod "$root"/cmd/otherlode-go/testdata/chi5/*/go.mod \
  "$root"/cmd/otherlode-go/testdata/echo4/*/go.mod "$root"/cmd/otherlode-go/testdata/echo5/*/go.mod \
  "$root"/cmd/otherlode-go/testdata/gin/*/go.mod "$root"/cmd/otherlode-go/testdata/grpc/*/go.mod \
  "$root"/cmd/otherlode-go/testdata/mux/*/go.mod; do
  dir=$(dirname "$mod")
  n=$((n + 1))
  work="$tmp/$n"
  cp -R "$dir" "$work"
  printf '\nreplace go.otherlode.dev/go => %s\n' "$root" >> "$work/go.mod"
  (cd "$work" && GOFLAGS=-mod=mod GOWORK=off go mod download) || {
    echo "go mod download failed for $dir" >&2
    exit 1
  }
done
mkdir "$tmp/list"
printf 'module list\n\ngo 1.26\n' > "$tmp/list/go.mod"
for module in github.com/go-chi/chi github.com/go-chi/chi/v5 github.com/labstack/echo/v4 \
  github.com/labstack/echo/v5 github.com/gin-gonic/gin github.com/gorilla/mux; do
  listing=$(cd "$tmp/list" && GOWORK=off go list -m -versions "$module")
  set -- $listing
  shift
  specs=
  for version in "$@"; do
    specs="$specs $module@$version"
  done
  [ -n "$specs" ] || { echo "no releases listed for $module" >&2; exit 1; }
  (cd "$tmp/list" && GOWORK=off go mod download $specs)
done
cache=$(go env GOMODCACHE)
for src in "$cache"/google.golang.org/grpc@v*; do
  n=$((n + 1))
  work="$tmp/$n"
  cp -R "$src" "$work"
  chmod -R u+w "$work"
  (cd "$work" && GOFLAGS=-mod=mod GOWORK=off go mod download)
done
echo "Downloaded the modules that the tests read."
