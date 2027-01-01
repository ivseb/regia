#!/usr/bin/env bash
# La prova usa un volume effimero. Per la vecchia demo il primo avvio genera i dati.
set -euo pipefail
image=${1:?}
container=$(docker run -d -p 127.0.0.1::8080 "$image")
trap 'docker rm -fv "$container" >/dev/null' EXIT
url="http://$(docker port "$container" 8080/tcp)"
for _ in $(seq 1 "${2:-120}"); do
  if curl -fs "$url/healthz" >/dev/null; then
    docker exec "$container" regia doctor
    docker stop -t 60 "$container" >/dev/null
    exit 0
  fi
  [ "$(docker inspect -f '{{.State.Running}}' "$container")" = true ] || break
  sleep 1
done
echo "Avvio fallito: $image" >&2
exit 1
