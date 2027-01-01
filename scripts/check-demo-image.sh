#!/usr/bin/env bash
# Prova la stessa immagine che verrà pubblicata. Il secondo avvio deve
# mantenere la sessione creata sul volume al primo accesso.
set -euo pipefail

image=${1:?indicare il nome dell’immagine demo}
production=${2:?indicare il nome dell’immagine di produzione}
# Confrontiamo l’intero inventario apk per rilevare anche dipendenze indirette.
packages() {
  docker run --rm --network none --entrypoint cat "$1" /lib/apk/db/installed
}
expected=$(packages "$production")
actual=$(packages "$image")
[[ -n "$expected" && "$actual" == "$expected" ]] || {
  echo "I pacchetti della demo differiscono da quelli di produzione" >&2
  exit 1
}
jar=$(mktemp)
container=""
cleanup() {
  rm -f "$jar"
  if [[ -n "$container" ]]; then
    docker rm -fv "$container" >/dev/null
  fi
}
trap cleanup EXIT

wait_ready() {
  for _ in {1..120}; do
    if docker exec "$container" /usr/local/bin/healthcheck 2>/dev/null; then
      base="http://$(docker port "$container" 8080/tcp)/api/v1"
      return
    fi
    [[ $(docker inspect -f '{{.State.Running}}' "$container") == true ]] || break
    sleep 1
  done
  docker logs --tail 20 "$container" >&2
  exit 1
}

container=$(docker run -d -p 127.0.0.1::8080 "$image")
wait_ready
docker exec "$container" /bin/sh -ec '
  for tool in bash curl wget python3; do
    if command -v "$tool"; then exit 1; fi
  done
  test ! -d /opt/demo/scripts
  test ! -d /opt/regia-demo/scripts
'
tenant=$(curl -fsS -c "$jar" -H 'Content-Type: application/json' \
  -d '{"email":"admin@demo.test","password":"prova-locale-2026!"}' "$base/auth/login" |
  jq -er '.tenants[] | select(.slug=="demo") | .tenant_id')
curl -fsS -b "$jar" -c "$jar" -H 'Content-Type: application/json' \
  -d "{\"tenant_id\":\"$tenant\"}" "$base/me/tenant" >/dev/null

requests() {
  curl -fsS -b "$jar" -G --data-urlencode 'q=tipo: business_request' "$base/elements" |
    jq -er '.items | select(length > 0) | map(.id) | sort | join(",")'
}
before=$(requests)
docker restart -t 60 "$container" >/dev/null
wait_ready
[[ $(requests) == "$before" ]]
docker stop -t 60 "$container" >/dev/null
