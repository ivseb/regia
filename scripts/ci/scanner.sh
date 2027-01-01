#!/usr/bin/env bash
# Usa le stesse versioni e impronte del client di pipeline anche sui runner ARM.
set -euo pipefail
tool=${1:?}
case "$tool" in syft|grype) ;; *) exit 2 ;; esac
image=$(awk -v tool="$tool" '$1=="FROM" && $4==tool {print $2}' deploy/Dockerfile.ci)
[[ "$image" =~ @sha256:[a-f0-9]{64}$ ]] || exit 2
id=$(docker create "$image")
trap 'docker rm "$id" >/dev/null' EXIT
mkdir -p "$RUNNER_TEMP/scanners"
docker cp "$id:/$tool" "$RUNNER_TEMP/scanners/$tool"
echo "$RUNNER_TEMP/scanners" >> "$GITHUB_PATH"
