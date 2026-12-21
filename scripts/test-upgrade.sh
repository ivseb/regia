#!/usr/bin/env bash
# Il migratore corrente legge le migrazioni originali fino a ciascun accorpamento.
# Non eseguiamo programmi presi dai vecchi tag.
set -euo pipefail
cd "$(dirname "$0")/.."
release=${1:?indicare il tag di rilascio}
dir=$(mktemp -d)
trap 'rm -rf "$dir"' EXIT
export_schema() {
  mkdir "$dir/$2"
  git archive "$1" migrations/ | tar -xf - -C "$dir/$2"
}
tag="refs/tags/$release"
export_schema "$tag" release
index=0
for bridge in 0ccbe5b05a99c774daaa4ee2518e98df3718154a 9b10cd9d339b7a91e64d7b3f27cea8a1e37c6541; do
  if git merge-base --is-ancestor "$tag" "$bridge"; then
    index=$((index+1))
    export_schema "$bridge" "$(printf 'bridge-%04d' "$index")"
  fi
done
echo "Aggiornamento da $release"
REGIA_TEST_SCHEMAS="$dir" go test -tags devtools -count=1 -v -run '^TestReleaseUpgrade$' ./internal/itest
