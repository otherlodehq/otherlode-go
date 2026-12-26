#!/usr/bin/env bash
# Runs one part of the tests that CI runs, on the go in PATH.
#
#   scripts/ci-test.sh check          gofmt, vet, build and the fast tests
#   scripts/ci-test.sh wiretest       the wiretest module
#   scripts/ci-test.sh full SHARD     one shard of the full suite
set -euo pipefail
cd "$(dirname "$0")/.."

check() {
  local unformatted
  unformatted=$(git ls-files -z '*.go' | xargs -0 gofmt -l)
  if [ -n "$unformatted" ]; then
    echo "gofmt needed on:"; echo "$unformatted"; exit 1
  fi
  go vet ./...
  go build ./...
  sh scripts/ci-download-modules.sh
  go test -short -count=1 -timeout 15m -skip '^TestParseCorpusAgainstGoCommand$' $(go list ./... | grep -v '/cmd/otherlode-go$')
  # These ./cmd/otherlode-go tests build one fixture at most.
  go test -short -count=1 -timeout 15m ./cmd/otherlode-go \
    -run '^Test(Parse|Refuses|ResponseFile|AMainIsTheTestMainByItsGeneratedFile|TestBinary|DemoEndToEnd|RuntimeTurnsOff|Version)'
  cd demo
  go vet ./...
  go test -count=1 ./...
}

wiretest() {
  cd wiretest
  go vet ./...
  go test -count=1 -timeout 30m ./...
}

full() { # shard
  local families='Gin|Echo4|Echo5|Chi|Mux|Grpc'
  sh scripts/ci-download-modules.sh
  case "$1" in
    gin) go test -count=1 -timeout 110m ./cmd/otherlode-go -run '^TestGin' ;;
    echo4) go test -count=1 -timeout 110m ./cmd/otherlode-go -run '^TestEcho4' ;;
    echo5) go test -count=1 -timeout 110m ./cmd/otherlode-go -run '^TestEcho5' ;;
    chi) go test -count=1 -timeout 110m ./cmd/otherlode-go -run '^TestChi' ;;
    mux-grpc) go test -count=1 -timeout 110m ./cmd/otherlode-go -run '^Test(Mux|Grpc)' ;;
    packages)
      go test -count=1 -timeout 110m $(go list ./... | grep -v '/cmd/otherlode-go$')
      cd demo
      go test -count=1 ./...
      ;;
    wiretest)
      cd wiretest
      go test -count=1 -timeout 110m ./...
      ;;
    rest) go test -count=1 -timeout 110m ./cmd/otherlode-go -skip "^Test($families)" ;;
    *) echo "unknown shard $1"; exit 1 ;;
  esac
}

case "${1-}" in
  check | wiretest) [ $# -eq 1 ] || exit 2; "$1" ;;
  full) [ $# -eq 2 ] || exit 2; full "$2" ;;
  *) echo "usage: scripts/ci-test.sh check | wiretest | full SHARD" >&2; exit 2 ;;
esac
