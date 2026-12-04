#!/usr/bin/env bash
# Esercizi e budget approvati di esempio nel tenant "demo" (solo sviluppo e prova), prima che le
# richieste entrino in Approvazione: nel processo di partenza la richiesta si approva dopo il budget
# (verifica di usabilità, N2). Esercizi 2026 (in corso) e 2027 (in pianificazione, alimenta la
# graduatoria); budget approvati per la firma digitale, la NIS2 e il registro DORA (2026) e per il
# portale clienti B2B (2027, deciso da sponsor, PMO e comitato investimenti).
# Uso: scripts/dev-demo-budget.sh [url]  — lo richiama dev-demo-data.sh; dev-demo-finance.sh aggiunge il resto.
set -euo pipefail
B=${1:-http://127.0.0.1:8080}; T=$(mktemp -d)
eval "$(grep -m1 '^PW=' "$(dirname "$0")/dev-seed.sh")"   # stessa password di sviluppo del seed
login() { curl -s -c $T/$1 -H 'Content-Type: application/json' -d "{\"email\":\"$1@demo.test\",\"password\":\"$PW\"}" $B/api/v1/auth/login > $T/$1.me; }
call() { local who=$1 m=$2 p=$3 body=${4:-} o=$T/.risposta c; if [ -n "$body" ]; then c=$(curl -s -o $o -w '%{http_code}' -b $T/$who -X $m -H 'Content-Type: application/json' -d "$body" "$B$p"); else c=$(curl -s -o $o -w '%{http_code}' -b $T/$who -X $m "$B$p"); fi; [ "$c" -lt 400 ] 2>/dev/null || echo "ATTENZIONE: $m $p ha risposto HTTP $c: $(head -c 300 $o)" >&2; cat $o; }
py() { python3 -c "import json,sys; d=json.load(sys.stdin); print($1)"; }
for u in admin dm sponsor pmo finanza; do login $u; done
DEMO=$(py 'next(t["tenant_id"] for t in d["tenants"] if t["slug"]=="demo")' < $T/admin.me)
for u in admin dm sponsor pmo finanza; do call $u POST /api/v1/me/tenant "{\"tenant_id\":\"$DEMO\"}" > /dev/null; done
req_key() { call dm GET "/api/v1/elements?q=$(python3 -c 'import sys,urllib.parse; print(urllib.parse.quote("tipo: business_request " + sys.argv[1]))' "$1")" | py 'd["items"][0]["key"]'; }

# I dati di esempio mostrano le due approvazioni distinte (budget, poi richiesta): le organizzazioni nuove
# approvano «insieme» (una catena sola), quindi qui si sceglie «separatamente» in modo esplicito.
call admin PUT /api/v1/budget/settings '{"approval_mode":"separate"}' > /dev/null

OV=$(call admin GET /api/v1/finance/overview)
# Non è ripetibile (gli esercizi si sovrapporrebbero): se ci sono già, si ferma.
if [ "$(echo "$OV" | py 'len(d.get("fiscal_years") or [])')" != "0" ]; then
  echo "Esercizi di esempio già presenti: salto."; rm -rf $T; exit 0
fi
cat_id() { echo "$OV" | py "next(c['id'] for c in d['categories'] if c['code']=='$1')"; }
PERS=$(cat_id PERS); SVIL=$(cat_id SVIL); CONS=$(cat_id CONS); LIC=$(cat_id LIC); CLOUD=$(cat_id CLOUD)
FS=$(echo "$OV" | py 'd["funding_sources"][0]["id"]')
FIRMA=$(req_key "firma digitale"); NIS2=$(req_key "incidenti significativi"); DORA=$(req_key "registro informazioni fornitori"); B2B=$(req_key "portale clienti B2B")

FY26=$(call admin POST /api/v1/finance/fiscal-years '{"name":"2026","start_date":"2026-01-01","end_date":"2026-12-31","envelope_cents":120000000}' | py 'd["id"]')
FY27=$(call admin POST /api/v1/finance/fiscal-years '{"name":"2027","start_date":"2027-01-01","end_date":"2027-12-31","envelope_cents":60000000}' | py 'd["id"]')

# Un nodo di budget per l'unità «IT Operations» in ogni esercizio: le sue richieste senza budget (es. il data
# warehouse) ricevono il nodo proposto dall'unità richiedente, e «Prepara il budget» mostra «Attinge da…».
UNIT_IT=$(call admin GET /api/v1/org/units | py 'next((u["id"] for u in d["items"] if u["name"]=="IT Operations"), "")')
if [ -n "$UNIT_IT" ]; then
  for fy in "$FY26 15000000" "$FY27 10000000"; do
    set -- $fy
    PER=$(call admin GET "/api/v1/budget/periods?fiscal_year_id=$1" | py 'd["items"][0]["id"]+" "+d["items"][0]["status"]+" "+str(d["items"][0]["root_id"])')
    set -- $1 $2 $PER
    [ "$4" = "planning" ] && call admin POST /api/v1/budget/periods/$3/open >/dev/null
    call admin POST /api/v1/budget/allocations "{\"period_id\":\"$3\",\"parent_id\":\"$5\",\"org_unit_id\":\"$UNIT_IT\",\"amount_cents\":$2}" >/dev/null
  done
fi

# Budget: bozza → invio (politica @budget) → decisioni: sponsor fino a 50 k€, poi PMO, oltre 250 k€ il comitato.
budget() { # $1 chiave, $2 esercizio, $3 righe JSON → id della bozza
  call admin POST /api/v1/finance/budgets "{\"element\":\"$1\",\"fiscal_year_id\":\"$2\",\"note\":\"Proposta iniziale\",\"lines\":$3}" | py 'd["id"]'
}
approve_all() { # $1 chiave: ogni passo aperto del budget lo decide chi può (sponsor, PMO, comitato: l'amministratore ne è membro)
  local who step
  for _ in 1 2 3; do
    for who in sponsor pmo admin; do
      step=$(call $who GET /api/v1/elements/$1 | py 'next((s["id"] for r in d["approvals"] if r["status"]=="pending" and r.get("subject")=="budget" for s in r["steps"] if s["can_decide"]), "")')
      [ -n "$step" ] && call $who POST /api/v1/approvals/steps/$step/decision '{"decision":"approved","comment":"Budget coerente con la stima"}' >/dev/null || true
    done
  done
}
for x in "$FIRMA $FY26 [{\"cost_category_id\":\"$PERS\",\"amount_cents\":2200000,\"funding_source_id\":\"$FS\"},{\"cost_category_id\":\"$LIC\",\"amount_cents\":1200000},{\"cost_category_id\":\"$CONS\",\"amount_cents\":800000}]" \
         "$NIS2 $FY26 [{\"cost_category_id\":\"$PERS\",\"amount_cents\":2500000},{\"cost_category_id\":\"$CONS\",\"amount_cents\":2000000}]" \
         "$DORA $FY26 [{\"cost_category_id\":\"$PERS\",\"amount_cents\":1800000},{\"cost_category_id\":\"$CONS\",\"amount_cents\":2400000}]" \
         "$B2B $FY27 [{\"cost_category_id\":\"$SVIL\",\"amount_cents\":18000000,\"period\":\"2027-03\"},{\"cost_category_id\":\"$CONS\",\"amount_cents\":7000000},{\"cost_category_id\":\"$CLOUD\",\"amount_cents\":3000000}]"; do
  set -- $x
  # La invia la finanza: chi chiede l'approvazione non ne decide i passi (separazione dei passi).
  ID=$(budget $1 $2 "$3"); call finanza POST /api/v1/finance/budgets/$ID/submit >/dev/null; approve_all $1
done
# Il 2027 resta in pianificazione e alimenta la graduatoria con il suo plafond.
call admin PATCH /api/v1/finance/fiscal-years/$FY27 '{"status":"planning"}' >/dev/null
call admin PUT /api/v1/finance/settings "{\"portfolio_fiscal_year_id\":\"$FY27\",\"portfolio_basis\":\"envelope\"}" >/dev/null
rm -rf $T
echo "Esercizi e budget approvati di esempio creati."
