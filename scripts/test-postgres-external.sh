#!/usr/bin/env bash
# Solo sul PostgreSQL usa e getta del job, senza ruoli o database preesistenti.
set -euo pipefail
# La prova usa le connessioni e la password temporanea definite qui sotto.
unset REGIA_CONFIG_FILE DATABASE_URL_FILE REGIA_APP_DATABASE_URL_FILE
unset REGIA_ADMIN_PASSWORD REGIA_ADMIN_PASSWORD_FILE REGIA_BACKUP_PASSPHRASE REGIA_BACKUP_PASSPHRASE_FILE
umask 077
: "${PGHOST:?serve il server isolato della prova}" "${PGUSER:?serve il ruolo di preparazione}"
psql -X -v ON_ERROR_STOP=1 -d postgres <<'SQL'
create role mytrack_owner login nosuperuser nocreaterole bypassrls;
create role mytrack_app login nosuperuser nocreaterole nobypassrls;
grant mytrack_app to mytrack_owner with inherit false, set true;
create database regia_smoke owner mytrack_owner;
SQL

dir=$(mktemp -d)
cleanup() {
  if [[ -n ${pid:-} ]]; then
    kill "$pid" 2>/dev/null || true
    wait "$pid" || true
  fi
  rm -rf "$dir"
}
trap cleanup EXIT

export REGIA_DATA_DIR="$dir/data"
mkdir -m 700 "$REGIA_DATA_DIR"
export DATABASE_URL="postgresql://mytrack_owner@/regia_smoke"
export REGIA_APP_DATABASE_URL="postgresql://mytrack_app@/regia_smoke"
export REGIA_DB_POOL_SIZE=6 REGIA_DB_ACQUIRE_TIMEOUT=5s REGIA_DB_CONNECT_TIMEOUT=5s REGIA_DB_LOCK_TIMEOUT=3s
export REGIA_HTTP_ADDR=127.0.0.1:18088
base="http://$REGIA_HTTP_ADDR"
binary=${REGIA_TEST_BINARY:-bin/regia}
"$binary" doctor
"$binary" migrate
"$binary" doctor
export REGIA_ADMIN_PASSWORD
REGIA_ADMIN_PASSWORD=$(openssl rand -hex 24)
"$binary" tenant create --slug smoke --name Smoke --admin-email admin@smoke.test >/dev/null
# Il cookie viene usato solo sulla connessione locale del job.
env -u REGIA_ADMIN_PASSWORD "$binary" serve --dev >"$dir/server.log" 2>&1 &
pid=$!
for _ in {1..60}; do
  kill -0 "$pid"
  if curl -fs "$base/readyz" >/dev/null; then break; fi
  sleep 1
done
curl -fsS "$base/readyz" >/dev/null
test ! -e "$REGIA_DATA_DIR/pg"
jq -n '{email:"admin@smoke.test",password:env.REGIA_ADMIN_PASSWORD}' |
  curl -fsS -c "$dir/session" -H 'Content-Type: application/json' --data-binary @- "$base/api/v1/auth/login" >/dev/null
unset REGIA_ADMIN_PASSWORD
curl -fsS -b "$dir/session" -H 'Content-Type: application/json' -d '{"name":"Collaudo"}' "$base/api/v1/teams" |
  jq -e '.id != null' >/dev/null
curl -fsS -b "$dir/session" "$base/api/v1/teams" |
  jq -e 'any(.items[]; .name == "Collaudo")' >/dev/null
echo "PostgreSQL esterno verificato, compresa la lettura del team appena creato"
