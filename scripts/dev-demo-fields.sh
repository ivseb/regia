#!/usr/bin/env bash
# Campi personalizzati di esempio nel tenant "demo" (sdlc.md §10; solo sviluppo e prova):
# sulle richieste: "Canale" (scelta multipla), "Piano di rilascio" (indirizzo web, obbligatorio
# da Pianificazione), "Link documento" (indirizzo web) e "Classificazione" (scelta, visibile solo
# se driver: normativo), con qualche valore sulle richieste già create. La data di go-live e il
# referente IT non sono campi: sono la «Data desiderata di go-live» dei dati della domanda e il
# ruolo «Referente IT» (verifica di usabilità, G16). Si può rilanciare: i campi esistenti restano,
# le regole si riapplicano.
# Uso: scripts/dev-demo-fields.sh [url]  — lo richiama dev-demo-data.sh.
set -euo pipefail
B=${1:-http://127.0.0.1:8080}; PW=${REGIA_DEV_PASSWORD:-'prova-locale-2026!'}; T=$(mktemp -d)
login() { curl -s -c $T/$1 -H 'Content-Type: application/json' -d "{\"email\":\"$1@demo.test\",\"password\":\"$PW\"}" $B/api/v1/auth/login > $T/$1.me; }
call() { local who=$1 m=$2 p=$3 body=${4:-} o=$T/.risposta c; if [ -n "$body" ]; then c=$(curl -s -o $o -w '%{http_code}' -b $T/$who -X $m -H 'Content-Type: application/json' -d "$body" "$B$p"); else c=$(curl -s -o $o -w '%{http_code}' -b $T/$who -X $m "$B$p"); fi; [ "$c" -lt 400 ] 2>/dev/null || echo "ATTENZIONE: $m $p ha risposto HTTP $c: $(head -c 300 $o)" >&2; cat $o; }
py() { python3 -c "import json,sys; d=json.load(sys.stdin); print($1)"; }
login admin
DEMO=$(py 'next(t["tenant_id"] for t in d["tenants"] if t["slug"]=="demo")' < $T/admin.me)
call admin POST /api/v1/me/tenant "{\"tenant_id\":\"$DEMO\"}" > /dev/null

# Campi (422 se esistono già: si va avanti).
field() { call admin POST /api/v1/fields "$1" > /dev/null; }
field '{"key":"canale","name":"Canale","data_type":"enum","multi":true,"aliases":["channel"],"help":"Da dove è arrivata la richiesta.",
  "options":[{"name":"Email","color":"accent"},{"name":"Telefono","color":"ok"},{"name":"Portale","color":"flag"},{"name":"Incontro","color":"muted"}]}'
field '{"key":"piano_rilascio","name":"Piano di rilascio","data_type":"url","help":"Il piano di rilascio concordato con l'"'"'esercizio: serve per pianificare."}'
field '{"key":"link_documento","name":"Link documento","data_type":"url","help":"Documento di analisi, capitolato o pagina di riferimento."}'
field '{"key":"classificazione","name":"Classificazione","data_type":"enum","help":"Classificazione delle informazioni trattate (solo per le richieste normative).",
  "options":[{"name":"Pubblica","color":"ok"},{"name":"Interna","color":""},{"name":"Riservata","color":"flag"},{"name":"Segreta","color":"danger"}],"default":"Interna"}'

# Associazioni alla richiesta, con sezioni, obblighi e visibilità.
assoc() { call admin PUT /api/v1/fields/$1/types/business_request "$2" > /dev/null; }
assoc canale          '{"section":"Origine","required":false,"required_from":"","visible_when":""}'
assoc piano_rilascio  '{"section":"Pianificazione","required":false,"required_from":"Pianificazione","visible_when":""}'
assoc link_documento  '{"section":"Origine","required":false,"required_from":"","visible_when":""}'
assoc classificazione '{"section":"Conformità","required":false,"required_from":"Triage","visible_when":"driver: normativo"}'
call admin PUT /api/v1/types/business_request/fields/order '{"fields":["canale","link_documento","urgenza","benefici_attesi","piano_rilascio","classificazione"]}' > /dev/null

# Valori sulle richieste di esempio (per titolo), con il lock ottimistico.
ARCH=$(call admin GET /api/v1/members | py 'next(m["id"] for m in d["items"] if m["display_name"]=="Elena Conti")')
key_of() { call admin GET "/api/v1/elements?q=$(python3 -c 'import sys,urllib.parse; print(urllib.parse.quote("tipo: business_request " + sys.argv[1]))' "$1")" | py 'd["items"][0]["key"] if d.get("items") else ""'; }
set_fields() {
  local q=$1 fields=$2
  local key; key=$(key_of "$q")
  [ -z "$key" ] && return 0
  local el; el=$(call admin GET /api/v1/elements/$key)
  local id ver; id=$(echo "$el" | py 'd["element"]["id"]'); ver=$(echo "$el" | py 'd["element"]["version"]')
  call admin PATCH /api/v1/elements/$id "{\"version\":$ver,\"fields\":$fields}" > /dev/null
}
# Data desiderata di go-live (dato della domanda) e referente IT (ruolo), dove mancano.
golive() {
  local key; key=$(key_of "$1"); [ -z "$key" ] && return 0
  local el; el=$(call admin GET /api/v1/elements/$key)
  [ "$(echo "$el" | py '(d.get("demand") or {}).get("desired_date") or ""')" != "" ] && return 0
  call admin PATCH /api/v1/demand/requests/$(echo "$el" | py 'd["element"]["id"]') "{\"desired_date\":\"$2\"}" > /dev/null
}
referente_it() {
  local key; key=$(key_of "$1"); [ -z "$key" ] && return 0
  call admin PUT /api/v1/elements/$key/stakeholders/it_contact "{\"member_id\":\"$2\",\"replace\":true}" > /dev/null
}
set_fields "registro informazioni fornitori" "{\"canale\":[\"Email\",\"Portale\"],\"classificazione\":\"Riservata\",\"link_documento\":\"https://www.eiopa.europa.eu/digital-operational-resilience-act-dora_en\",\"piano_rilascio\":\"https://intranet.example.com/releases/dora\"}"
set_fields "incidenti significativi" "{\"canale\":[\"Incontro\"],\"classificazione\":\"Riservata\",\"piano_rilascio\":\"https://intranet.example.com/releases/nis2\"}"
set_fields "portale clienti" "{\"canale\":[\"Portale\",\"Telefono\"],\"piano_rilascio\":\"https://intranet.example.com/releases/b2b\"}"
set_fields "firma digitale" "{\"canale\":[\"Email\"],\"link_documento\":\"https://www.agid.gov.it/it/piattaforme/firma-elettronica-qualificata\",\"piano_rilascio\":\"https://intranet.example.com/releases/firma\"}"
golive "registro informazioni fornitori" 2027-03-31
golive "incidenti significativi" 2026-12-20
golive "portale clienti" 2027-06-30
golive "firma digitale" 2027-02-28
referente_it "registro informazioni fornitori" "$ARCH"
referente_it "portale clienti" "$ARCH"
set_fields "data warehouse" "{\"canale\":[\"Telefono\"]}"
rm -rf $T
echo "Campi personalizzati di esempio pronti."
