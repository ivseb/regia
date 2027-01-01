#!/usr/bin/env bash
# I due workflow lavorano in parallelo. Pubblicano separatamente l'identità di quello che
# hanno compilato, così una prova non può essere attribuita a byte diversi sullo stesso commit.
set -euo pipefail
version=$(git describe --tags --always)
version=${version#v}
commit=$(git rev-parse HEAD)
short=$(git rev-parse --short HEAD)
mkdir -p bin/identities
echo "$version" > bin/version
export CGO_ENABLED=0 GOOS=linux GOARCH=amd64

build() {
  local name=$1 digest
  shift
  go build -trimpath "$@" -ldflags "-s -w -X main.version=$version -X main.commit=$short" -o "bin/$name" ./cmd/regia
  digest=$(shasum -a 256 "bin/$name" | cut -d' ' -f1)
  jq -n --arg version "$version" --arg commit "$commit" --arg digest "sha256:$digest" \
    '{version:$version, commit:$commit, digest:$digest}' > "bin/identities/$name.json"
}

case "$1" in
  ci) build regia ;;
  e2e) ;;
  *) exit 2 ;;
esac
build regia-dev -tags devtools
