#!/bin/bash
# Avvio dell'immagine demo (deploy/Dockerfile.demo): al primo avvio crea le organizzazioni di prova e
# carica i dati demo, poi avvia Regia; dopo, avvia e basta.
set -euo pipefail
DATA=${REGIA_DATA_DIR:-/data}
BIN=/usr/local/bin/regia
PRONTA="$DATA/.demo-pronta"
if [ ! -f "$PRONTA" ]; then
  echo "demo: primo avvio, preparo le organizzazioni di prova (qualche minuto)…"
  cd /opt/regia-demo
  DATA="$DATA" M="$BIN" bash scripts/dev-seed.sh
  "$BIN" serve --dev --data "$DATA" --http 127.0.0.1:8090 &
  pid=$!
  for _ in $(seq 1 180); do curl -fs http://127.0.0.1:8090/healthz >/dev/null 2>&1 && break; sleep 1; done
  M="$BIN" bash scripts/dev-demo-data.sh http://127.0.0.1:8090 || echo "demo: alcuni dati di prova non sono stati caricati, Regia parte lo stesso" >&2
  kill -TERM "$pid"; wait "$pid" || true
  touch "$PRONTA"
  echo "demo: pronta. Accesso: admin@demo.test con la password di sviluppo (prova-locale-2026!)."
fi
exec "$BIN" serve --dev --data "$DATA" --http "${REGIA_HTTP_ADDR:-:8080}"
