#!/usr/bin/env bash
# Accorpa tutte le migrazioni di migrations/ in una base unica (0000_baseline.sql).
#
# Uso: scripts/squash-migrations.sh
#
# Passi:
#   1. applica le migrazioni attuali a un Postgres temporaneo ed esporta lo schema;
#   2. scrive la base, aggiunge le versioni accorpate a squashed.txt e toglie i file;
#   3. applica la base a un secondo database vuoto e confronta i due schemi:
#      se differiscono ripristina i file e si ferma.
#
# Prima di pubblicare il risultato ogni ambiente deve avere già applicato tutte le
# migrazioni accorpate: un database rimasto indietro non si può più aggiornare con
# la versione che contiene la base (il motore lo ferma con un messaggio).
# Servono initdb, pg_ctl, pg_dump e psql nel PATH (o in PG_BIN).
set -euo pipefail
# Il migratore lavora soltanto sui database temporanei specificati qui sotto.
unset REGIA_CONFIG_FILE DATABASE_URL_FILE REGIA_APP_DATABASE_URL_FILE

root=$(cd "$(dirname "$0")/.." && pwd)
mig="$root/migrations"
bin=${PG_BIN:+$PG_BIN/}
work=$(mktemp -d)
port=55499
export LC_ALL=C LANG=C

cleanup() {
  "${bin}pg_ctl" -D "$work/data" -m fast stop >/dev/null 2>&1 || true
  rm -rf "$work"
}
trap cleanup EXIT

psqlw() { "${bin}psql" -h "$work" -p $port -U mytrack_owner -v ON_ERROR_STOP=1 -qAt "$@"; }

"${bin}initdb" -D "$work/data" -U mytrack_owner --auth=trust -E UTF8 >/dev/null
"${bin}pg_ctl" -D "$work/data" -o "-k $work -p $port -c listen_addresses=''" -l "$work/log" start >/dev/null
for _ in $(seq 30); do psqlw -d postgres -c "select 1" >/dev/null 2>&1 && break; sleep 0.5; done
psqlw -d postgres -c "create role mytrack_app login password 'app'"

migrate() {
  DATABASE_URL="postgres://mytrack_owner@/$1?host=$work&port=$port" \
    REGIA_APP_DATABASE_URL="postgres://mytrack_app:app@/$1?host=$work&port=$port" \
    "$work/regia" migrate >/dev/null
}
schema() {
  # Lo schema senza la tabella delle versioni, che il motore crea da sé.
  "${bin}pg_dump" -h "$work" -p $port -U mytrack_owner -d "$1" --no-owner --inserts \
    --exclude-table=schema_migrations | sed -E '/^\\(un)?restrict /d'
}

(cd "$root" && go build -o "$work/regia" ./cmd/regia)
psqlw -d postgres -c "create database prima"
migrate prima
schema prima >"$work/prima.sql"

# I file da accorpare: tutte le migrazioni, base precedente compresa.
files=()
for f in "$mig"/*.sql; do files+=("$(basename "$f")"); done
last=${files[${#files[@]}-1]}
last=${last%.sql}
backup="$work/files"
mkdir -p "$backup"
cp "$mig"/*.sql "$backup/"
cp "$mig/squashed.txt" "$backup/"

restore() {
  rm -f "$mig"/*.sql
  cp "$backup"/*.sql "$mig/"
  cp "$backup/squashed.txt" "$mig/"
}

{
  cat "$backup/squashed.txt"
  for f in "${files[@]}"; do
    [ "$f" = 0000_baseline.sql ] && continue
    printf '%s %s\n' "${f%.sql}" "$(shasum -a 256 "$mig/$f" | cut -d' ' -f1)"
  done
} >"$work/squashed.txt"

{
  cat <<EOF
-- regia:baseline
-- Base unica: lo schema prodotto dalle migrazioni fino a $last, accorpate da
-- scripts/squash-migrations.sh ed elencate in squashed.txt (il loro testo è nella storia di git).
-- Non si modifica: le modifiche allo schema vanno in nuove migrazioni numerate.

do \$\$
begin
  if not exists (select 1 from pg_roles where rolname = 'mytrack_app') then
    create role mytrack_app login;
  end if;
end \$\$;

EOF
  # Le impostazioni valgono solo per la transazione della base; il search_path vuoto
  # di pg_dump resterebbe invece sulla connessione del motore.
  sed -E \
    -e '/^-- Dumped (from|by)/d' \
    -e "/^SELECT pg_catalog.set_config\('search_path'/d" \
    -e 's/^SET ([a-z_]+) = /SET LOCAL \1 = /' \
    -e 's/^ALTER DEFAULT PRIVILEGES FOR ROLE [a-z_"]+ /ALTER DEFAULT PRIVILEGES /' \
    "$work/prima.sql"
} >"$work/baseline.sql"

rm -f "$mig"/*.sql
cp "$work/baseline.sql" "$mig/0000_baseline.sql"
cp "$work/squashed.txt" "$mig/squashed.txt"

(cd "$root" && go build -o "$work/regia" ./cmd/regia)
psqlw -d postgres -c "create database dopo"
if ! migrate dopo; then
  restore
  echo "la base non si applica a un database vuoto: file ripristinati" >&2
  exit 1
fi
schema dopo >"$work/dopo.sql"
# Postgres può scrivere un'espressione con parentesi raggruppate in modo diverso
# (a and b and c): se è l'unica differenza gli schemi sono equivalenti.
same=identico
if ! diff -q "$work/prima.sql" "$work/dopo.sql" >/dev/null; then
  same="equivalente (cambiano solo le parentesi)"
fi
if ! diff -q <(tr -d '()' <"$work/prima.sql") <(tr -d '()' <"$work/dopo.sql") >/dev/null; then
  diff "$work/prima.sql" "$work/dopo.sql" | head -40 >&2 || true
  restore
  echo "lo schema della base differisce da quello delle migrazioni: file ripristinati" >&2
  exit 1
fi
echo "accorpate ${#files[@]} migrazioni fino a $last in migrations/0000_baseline.sql; schema $same"
