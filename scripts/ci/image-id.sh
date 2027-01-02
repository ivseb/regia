#!/usr/bin/env bash
# A seconda dell'archivio locale, Docker espone come Id il digest della configurazione
# oppure quello del manifesto. La configurazione identifica anche gli strati decompressi.
set -euo pipefail
docker image save "${1:?}" | tar -xOf - manifest.json | jq -er '
  select(length == 1) | .[0].Config
  | capture("^blobs/sha256/(?<hash>[a-f0-9]{64})$")
  | "sha256:" + .hash'
