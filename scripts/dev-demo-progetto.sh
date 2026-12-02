#!/usr/bin/env bash
# Il progetto del Portale clienti B2B (DEM-3) nel tenant "demo" (solo sviluppo e prova): il
# comitato investimenti lo approva in una seduta straordinaria di ieri, la richiesta passa in
# Pianificazione e diventa un progetto con un work package per ogni applicazione impattata.
# Così la visita guidata «La storia di una richiesta» ha anche il passo del progetto.
# Uso: scripts/dev-demo-progetto.sh [url]  — alla fine di dev-demo-data.sh (lo richiama lui):
# gli script prima trovano la richiesta ancora in attesa del comitato, come sempre.
set -euo pipefail
B=${1:-http://127.0.0.1:8080}; PW=${REGIA_DEV_PASSWORD:-'prova-locale-2026!'}; T=$(mktemp -d)
login() { curl -s -c $T/$1 -H 'Content-Type: application/json' -d "{\"email\":\"$1@demo.test\",\"password\":\"$PW\"}" $B/api/v1/auth/login > $T/$1.me; }
call() { local who=$1 m=$2 p=$3 body=${4:-} o=$T/.risposta c; if [ -n "$body" ]; then c=$(curl -s -o $o -w '%{http_code}' -b $T/$who -X $m -H 'Content-Type: application/json' -d "$body" "$B$p"); else c=$(curl -s -o $o -w '%{http_code}' -b $T/$who -X $m "$B$p"); fi; [ "$c" -lt 400 ] 2>/dev/null || echo "ATTENZIONE: $m $p ha risposto HTTP $c: $(head -c 300 $o)" >&2; cat $o; }
py() { python3 -c "import json,sys; d=json.load(sys.stdin); print($1)"; }
for u in admin dm sponsor pmo lead richiedente; do login $u; done
python3 -c "import json,sys; d=json.load(open(sys.argv[1])); sys.exit(0 if 'tenants' in d else 1)" $T/admin.me 2>/dev/null || { echo "Accesso di admin@demo.test non riuscito su $B: controlla REGIA_DEV_PASSWORD (va scritta la password vera, non «…»). Risposta: $(head -c 200 $T/admin.me)" >&2; exit 1; }
DEMO=$(py 'next(t["tenant_id"] for t in d["tenants"] if t["slug"]=="demo")' < $T/admin.me)
# L'accesso apre l'ultima organizzazione usata (admin può venire da «classica» o «banca»): ognuno passa
# a «demo» e l'identificativo di membro si legge dopo, in quella organizzazione.
me() { call $1 POST /api/v1/me/tenant "{\"tenant_id\":\"$DEMO\"}" > /dev/null; call $1 GET /api/v1/me | py 'd["active_tenant"]["member_id"]'; }
ADMIN=$(me admin); SPONSOR=$(me sponsor); DM=$(me dm); PMO=$(me pmo)
B2B=$(call dm GET "/api/v1/elements?q=$(python3 -c 'import urllib.parse; print(urllib.parse.quote("tipo: business_request portale clienti B2B"))')" | py 'd["items"][0]["key"]')
BODY=$(call admin GET /api/v1/governance/bodies | py 'next(b["id"] for b in d["items"] if b["kind"]=="investment_committee")')

# La richiesta lascia l'ordine del giorno della prossima seduta: la decide la seduta straordinaria.
for M in $(call pmo GET /api/v1/governance/meetings | py '" ".join(m["id"] for m in d["items"] if m.get("status") in ("planned","convened"))'); do
  call pmo GET /api/v1/governance/meetings/$M | python3 -c "import json,sys; d=json.load(sys.stdin); sys.exit(0 if any(i.get('key')=='$B2B' for i in d.get('items',[])) else 1)" \
    && call pmo DELETE /api/v1/governance/meetings/$M/items/$B2B > /dev/null
done

# Seduta straordinaria di ieri: presenti presidente, sponsor e demand manager (quorum 2), il PMO verbalizza.
IERI=$(python3 -c "
import datetime as d
from zoneinfo import ZoneInfo
y=d.date.today()-d.timedelta(days=1)
print(d.datetime(y.year,y.month,y.day,17,tzinfo=ZoneInfo('Europe/Rome')).isoformat())")
M=$(call pmo POST /api/v1/governance/meetings "{\"body_id\":\"$BODY\",\"title\":\"Comitato investimenti, seduta straordinaria\",\"scheduled_at\":\"$IERI\",
  \"location\":\"Sala del consiglio, 3° piano\",\"propose\":false}" | py 'd["id"]')
call pmo POST /api/v1/governance/meetings/$M/items "{\"element\":\"$B2B\"}" > /dev/null
call pmo POST /api/v1/governance/meetings/$M/status '{"status":"convened"}' > /dev/null
call pmo POST /api/v1/governance/meetings/$M/status '{"status":"held"}' > /dev/null
call pmo PUT /api/v1/governance/meetings/$M/attendance "{\"attendance\":[{\"member_id\":\"$ADMIN\",\"present\":true},{\"member_id\":\"$SPONSOR\",\"present\":true},{\"member_id\":\"$DM\",\"present\":true},{\"member_id\":\"$PMO\",\"present\":true}]}" > /dev/null
call admin POST /api/v1/governance/meetings/$M/items/$B2B/decision \
  '{"decision":"approved","note":"Approvato: leva principale del piano commerciale 2027, rilascio a fasi a partire dall’area riservata."}' > /dev/null
call admin POST /api/v1/governance/meetings/$M/minutes/approve > /dev/null

# Con l'approvazione la richiesta passa in Pianificazione e il progetto nasce da solo (impostazione
# dei progetti «dalla richiesta approvata»); se l'impostazione è spenta lo si crea qui.
PRJ=$(call dm GET /api/v1/demand/requests/$B2B/project | py '(d.get("project") or {}).get("key") or ""')
[ -n "$PRJ" ] || PRJ=$(call dm POST /api/v1/demand/requests/$B2B/project '{}' | py 'd["project"]["key"]')
# Il progetto nato dall'approvazione eredita sponsor e PMO; PM e referente di business li assegna il PMO
# (dalla terza ondata di correzioni, G20, il piano e i ruoli del progetto li gestisce chi ha un ruolo sul progetto).
call pmo PUT /api/v1/elements/$PRJ/stakeholders/project_manager "{\"member_id\":\"$(me lead)\",\"replace\":true}" > /dev/null
call pmo PUT /api/v1/elements/$PRJ/stakeholders/business_owner "{\"member_id\":\"$(me richiedente)\",\"replace\":true}" > /dev/null
WP=$(call dm GET /api/v1/projects/$PRJ/plan | python3 -c "
import json,sys
def wp(x):
    if isinstance(x, dict): return (x.get('kind') == 'work_package') + sum(wp(v) for v in x.values())
    if isinstance(x, list): return sum(wp(v) for v in x)
    return 0
print(wp(json.load(sys.stdin)))" 2>/dev/null || echo "?")
rm -rf $T
echo "Progetto $PRJ dal $B2B approvato dal comitato: $WP work package sulle applicazioni impattate."
