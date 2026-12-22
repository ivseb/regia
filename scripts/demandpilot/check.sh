#!/bin/sh
# Le prove devono poter modificare la riservatezza di una richiesta sintetica
# senza usare né il database dello sviluppatore né le sue credenziali.
set -eu
cd "$(dirname "$0")"
binary=${1:-../../bin/regia-dev}
test -x "$binary"
unset DATABASE_URL_FILE REGIA_APP_DATABASE_URL_FILE REGIA_ADMIN_PASSWORD_FILE REGIA_CONFIG_FILE
unset PGHOSTADDR PGOPTIONS PGSERVICE PGSSLMODE PGPASSWORD
export PATH="${REGIA_PG_BIN:?}:$PATH"
dir=$(mktemp -d /tmp/regia-demand.XXXXXXXX)
cleanup() {
    if test -f "$dir/pg/postmaster.pid"; then
        pg_ctl -D "$dir/pg" -m fast -w stop || return 1
    fi
    rm -rf "$dir"
}
trap cleanup EXIT
export PGHOST="$dir" PGUSER=postgres PGDATABASE=pilot PGPORT=55482
initdb -U postgres --no-locale -E UTF8 --auth-local=trust --auth-host=reject -D "$dir/pg" >/dev/null
pg_ctl -D "$dir/pg" -o "-h '' -p $PGPORT -k $dir" -l "$dir/server.log" -w start
createdb pilot
export PILOT_URL="postgresql://postgres@/pilot?host=$dir&port=$PGPORT&sslmode=disable"
export DATABASE_URL="$PILOT_URL"
export REGIA_APP_DATABASE_URL="postgresql://mytrack_app@/pilot?host=$dir&port=$PGPORT&sslmode=disable"
REGIA_ADMIN_PASSWORD="$(openssl rand -hex 21)Aa!"
export REGIA_ADMIN_PASSWORD
"$binary" bench seed --data "$dir/data" --dev --tenant bench --members 500 --elements 20000 --batch 5000 >"$dir/seed.log" 2>&1 || {
    echo 'bench seed' >&2
    exit 1
}
unset REGIA_ADMIN_PASSWORD DATABASE_URL REGIA_APP_DATABASE_URL
../generate-queries.sh --check
go test -mod=readonly -count=1 -v .
