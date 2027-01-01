#!/usr/bin/env bash
# Il confronto usa la stessa banca dati prima e dopo, separatamente per architettura.
set -euo pipefail

latest() {
  local tag sha
  tag=$(gh api "repos/$GITHUB_REPOSITORY/releases/latest" --jq .tag_name)
  [[ "$tag" =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]] || exit 2
  sha=$(gh api "repos/$GITHUB_REPOSITORY/commits/$tag" --jq .sha)
  [[ "$sha" =~ ^[0-9a-f]{40}$ ]] || exit 2
  echo "version=${tag#v}"
  echo "source=$sha"
}

compare() {
  local arch before after improved=false
  for arch in amd64 arm64; do
    before=$(cat "verified-$arch/before")
    after=$(cat "verified-$arch/after")
    [[ "$before" =~ ^[0-9]+$ && "$after" =~ ^[0-9]+$ ]] || exit 2
    echo "$arch · vulnerabilità correggibili nella base da $before a $after" >> "$GITHUB_STEP_SUMMARY"
    if (( after > before )); then echo "Regressione su $arch" >&2; exit 1; fi
    if (( after < before )); then improved=true; fi
  done
  if [ "$improved" = true ] || [ "$FORCE" = true ]; then
    current=$(latest)
    test "$current" = "$(printf 'version=%s\nsource=%s' "$VERSION" "$SOURCE")"
    echo "publish=true" >> "$GITHUB_OUTPUT"
  fi
}

case "$1" in
  inspect)
    latest >> "$GITHUB_OUTPUT"
    ;;
  compare) compare ;;
  scan)
    grype "$2" --platform "linux/$3" --only-fixed -o json --file "$4.json"
    jq -e '[.matches[] | select(.artifact.type=="apk" or
      (.artifact.type=="go-module" and .artifact.name=="stdlib"))] | length' "$4.json" > "$4"
    ;;
  *) exit 2 ;;
esac
