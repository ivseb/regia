#!/usr/bin/env bash
# Prepara un archivio riutilizzabile della cartella dati demo (seed + dati demo) per gli E2E in CI,
# così gli shard non ripetono la popolazione iniziale. Uso: scripts/e2e-prepare-seed.sh [archivio]
set -euo pipefail

out=${1:-e2e-seed.tar.zst}
root=$(cd "$(dirname "$0")/.." && pwd)
bin=${E2E_BIN:-$root/bin/regia-dev}
port=${E2E_PORT:-8149}
url="http://127.0.0.1:${port}"

if [ ! -x "$bin" ]; then
  echo "manca il binario di sviluppo eseguibile: $bin" >&2
  exit 1
fi

# Isola l'ambiente da eventuali variabili di un'istanza locale configurata nella shell.
for var in $(env | awk -F= '/^REGIA_/ {print $1}'); do
  if [ "$var" != "REGIA_PG_BIN" ] && [ "$var" != "REGIA_DEV_PASSWORD" ]; then
    unset "$var"
  fi
done
unset DATABASE_URL DATABASE_URL_FILE
export REGIA_PG_TEST_NOFSYNC=1
export REGIA_LOG_FORMAT=text

# Percorso corto: il socket Unix di Postgres (<data>/run/.s.PGSQL.5432) ha un limite di ~100 caratteri.
dir=$(mktemp -d /tmp/regia-e2e-seed.XXXXXX)
data="$dir/data"
server_pid=""

cleanup() {
  if [ -n "$server_pid" ] && kill -0 "$server_pid" 2>/dev/null; then
    kill -TERM "$server_pid" 2>/dev/null || true
    wait "$server_pid" 2>/dev/null || true
  fi
  rm -rf "$dir"
}
trap cleanup EXIT

t0=$(date +%s)
DATA="$data" M="$bin" bash "$root/scripts/dev-seed.sh" >"$dir/seed.log" 2>&1 || {
  cat "$dir/seed.log" >&2
  exit 1
}

"$bin" serve --data "$data" --dev --http "127.0.0.1:${port}" >"$dir/server.log" 2>&1 &
server_pid=$!

ready=0
for _ in $(seq 1 240); do
  if ! kill -0 "$server_pid" 2>/dev/null; then
    cat "$dir/server.log" >&2
    exit 1
  fi
  if curl -fs "${url}/readyz" >/dev/null 2>&1; then
    ready=1
    break
  fi
  sleep 0.25
done
if [ "$ready" -ne 1 ]; then
  echo "il server Regia non risponde su ${url}/readyz" >&2
  cat "$dir/server.log" >&2
  exit 1
fi

DATA="$data" M="$bin" bash "$root/scripts/dev-demo-data.sh" "$url" >"$dir/demo.log" 2>&1 || {
  cat "$dir/demo.log" >&2
  exit 1
}

# Arresto pulito: Postgres svuota i buffer e rimuove postmaster.pid prima di archiviare la cartella.
kill -TERM "$server_pid"
wait "$server_pid" || true
server_pid=""

if [ -f "$data/pg/postmaster.pid" ]; then
  echo "postmaster.pid ancora presente dopo l'arresto del server" >&2
  exit 1
fi
rm -rf "$data/run"

mkdir -p "$(dirname "$out")"
case "$out" in
  # La demo usa un backup logico per poterlo ripristinare anche su altre architetture.
  *.tar)
    # Solo la chiave dei connettori fittizi serve per ricifrarli al primo avvio.
    mv "$data/keys/secrets.key" "$dir/secrets.key"
    rm -rf "$data/keys"
    mkdir -m 700 "$data/keys"
    mv "$dir/secrets.key" "$data/keys/"
    "$bin" backup --data "$data" --out "$out"
    ;;
  *.tar.zst) tar --zstd -cf "$out" -C "$dir" data ;;
  *) tar -czf "$out" -C "$dir" data ;;
esac

t1=$(date +%s)
echo "[e2e-seed] archivio $out pronto in $((t1 - t0)) s ($(du -h "$out" | cut -f1))"
