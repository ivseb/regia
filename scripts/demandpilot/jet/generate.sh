#!/bin/sh
set -eu

cd "$(dirname "$0")"
: "${PGHOST:?}" "${PGDATABASE:?}"
# Jet include il nome del database nel percorso. Lo escludiamo dagli import Go.
out=$(mktemp -d)
trap 'rm -rf "$out"' EXIT
jet -source=postgres -dsn='application_name=demandpilot' -schema=public \
    -tables=ext_demand,org_units,elements -ignore-views='*' -ignore-enums='*' \
    -skip-model -path="$out"
# Se manca una tabella, fallire prima di riusare un descrittore obsoleto.
src="$out/$PGDATABASE/public/table"
for name in ext_demand org_units elements; do
    test -s "$src/$name.go" || { echo "Tabella assente: $name" >&2; exit 1; }
done
mkdir -p table
cp "$src/"*.go table/
