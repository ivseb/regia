#!/usr/bin/env bash
# Pochi dati di esempio in un'organizzazione portata al modello «Demand snello, valutazioni nel progetto»
# (docs/sviluppo/valutazioni-progetto.md; solo sviluppo e prova): due richieste con la stima di massima, un
# progetto con due work package su applicazioni diverse e le valutazioni aperte dalla regola del work package.
# Uso: scripts/dev-demo-snello.sh <url> <slug>  — dopo «regia tenant apply-model --slug <slug> --model demand_snello».
# Accede come admin@demo.test, che deve essere amministratore dell'organizzazione.
set -euo pipefail
B=${1:?uso: dev-demo-snello.sh <url> <slug>}; S=${2:?uso: dev-demo-snello.sh <url> <slug>}
PW=${REGIA_DEV_PASSWORD:-'prova-locale-2026!'}; T=$(mktemp -d)
login() { curl -s -c $T/$1 -H 'Content-Type: application/json' -d "{\"email\":\"$1@demo.test\",\"password\":\"$PW\"}" $B/api/v1/auth/login > $T/$1.me; }
call() { local who=$1 m=$2 p=$3 body=${4:-} o=$T/.risposta c; if [ -n "$body" ]; then c=$(curl -s -o $o -w '%{http_code}' -b $T/$who -X $m -H 'Content-Type: application/json' -d "$body" "$B$p"); else c=$(curl -s -o $o -w '%{http_code}' -b $T/$who -X $m "$B$p"); fi; [ "$c" -lt 400 ] 2>/dev/null || echo "ATTENZIONE: $m $p ha risposto HTTP $c: $(head -c 300 $o)" >&2; cat $o; }
py() { python3 -c "import json,sys; d=json.load(sys.stdin); print($1)"; }
login admin
TEN=$(py "next(t['tenant_id'] for t in d['tenants'] if t['slug']=='$S')" < $T/admin.me)
call admin POST /api/v1/me/tenant "{\"tenant_id\":\"$TEN\"}" > /dev/null
ME=$(call admin GET /api/v1/me | py 'd["active_tenant"]["member_id"]')
move() { call admin POST /api/v1/elements/$1/transitions "{\"to\":\"$2\"}" > /dev/null; }

# Team e applicazioni: il CRM è critico (security review), il sito no.
call admin POST /api/v1/teams "{\"name\":\"Canali digitali\",\"lead_id\":\"$ME\"}" > /dev/null
call admin POST /api/v1/architecture/applications/import '{"csv":"codice,nome,team,criticita\nCRM,CRM clienti,Canali digitali,alta\nSITO,Sito pubblico,Canali digitali,bassa\n"}' > /dev/null
APPS=$(call admin GET /api/v1/architecture/applications)
app() { echo "$APPS" | py "next(a['id'] for a in d['items'] if a['code']=='$1')"; }
TEAM=$(call admin GET /api/v1/teams | py "next(t['id'] for t in d['items'] if t['name']=='Canali digitali')")

# Due richieste con la stima di massima: costi (minimo e massimo) e, nella descrizione, tempi e applicazioni.
for r in "Nuovo CRM per la rete commerciale|6-9 mesi; CRM clienti, Sito pubblico|80|150" "Area riservata del sito|3 mesi; Sito pubblico|20|40"; do
  IFS='|' read -r title desc lo hi <<< "$r"
  ID=$(call admin POST /api/v1/demand/requests "{\"title\":\"$title\",\"description\":\"Stima di massima: $desc.\",\"fields\":{\"urgenza\":\"Media\"}}" | py 'd["id"]')
  call admin PATCH /api/v1/demand/requests/$ID "{\"estimate_low_cents\":$((lo*100000)),\"estimate_high_cents\":$((hi*100000))}" > /dev/null
  for to in Inviata Triage "Stima di massima"; do move $ID "$to"; done
done

# Un progetto con due work package; il CRM passa a «Proposto» e la regola apre le sue valutazioni.
PRJ=$(call admin POST /api/v1/projects '{"title":"Nuovo CRM","template":"mixed"}' | py 'd["key"]')
wp() { call admin POST /api/v1/projects/$PRJ/items "{\"kind\":\"work_package\",\"title\":\"$1\",\"delivery_mode\":\"agile\",\"team_id\":\"$TEAM\",\"application_id\":\"$(app $2)\",\"estimate_effort_days\":$3}" | py 'd["id"]'; }
CRM=$(wp "CRM clienti" CRM 40)
wp "Sito pubblico" SITO 10 > /dev/null
move $CRM Proposto
echo "Progetto $PRJ: valutazioni aperte sul work package del CRM."
