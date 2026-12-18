#!/usr/bin/env bash
# Esegue una parte delle prove d'integrazione: le funzioni Test di internal/itest, in ordine
# alfabetico, prese una ogni N a partire dalla I-esima. In CI le N parti girano in parallelo.
# Uso: scripts/itest-shard.sh I N [opzioni di go test, per esempio -race]
set -euo pipefail
i=${1:?indice della parte, da 1}; n=${2:?numero di parti}; shift 2
tests=$(go test -tags devtools -list '^Test' ./internal/itest | grep '^Test' | sort | awk -v i="$i" -v n="$n" 'NR % n == i % n')
if [ -z "$tests" ]; then
  echo "nessuna prova nella parte $i di $n"
  exit 0
fi
echo "parte $i di $n: $(echo "$tests" | wc -l | tr -d ' ') prove"
exec go test -tags devtools -count=1 -timeout 30m "$@" -run "^($(echo "$tests" | paste -sd '|' -))\$" ./internal/itest
