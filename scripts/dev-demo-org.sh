#!/usr/bin/env bash
# Pochi dati di esempio in un'organizzazione qualsiasi (solo sviluppo e prova), per vedere a confronto
# organizzazioni con modelli diversi: un team, tre applicazioni e tre richieste a punti diversi del percorso.
# Le fasi vengono dal processo dell'organizzazione: lo script segue le transizioni che il processo ammette,
# quindi funziona con il modello classico, con «Demand snello» e con «Banca e assicurazione».
# Uso: scripts/dev-demo-org.sh <url> <slug>  — accede come admin@demo.test, amministratore dell'organizzazione.
set -euo pipefail
B=${1:?uso: dev-demo-org.sh <url> <slug>}; S=${2:?uso: dev-demo-org.sh <url> <slug>}
PW=${REGIA_DEV_PASSWORD:-'prova-locale-2026!'}; T=$(mktemp -d)
login() { curl -s -c $T/$1 -H 'Content-Type: application/json' -d "{\"email\":\"$1@demo.test\",\"password\":\"$PW\"}" $B/api/v1/auth/login > $T/$1.me; }
call() { local who=$1 m=$2 p=$3 body=${4:-} o=$T/.risposta c; if [ -n "$body" ]; then c=$(curl -s -o $o -w '%{http_code}' -b $T/$who -X $m -H 'Content-Type: application/json' -d "$body" "$B$p"); else c=$(curl -s -o $o -w '%{http_code}' -b $T/$who -X $m "$B$p"); fi; [ "$c" -lt 400 ] 2>/dev/null || echo "ATTENZIONE: $m $p ha risposto HTTP $c: $(head -c 300 $o)" >&2; cat $o; }
py() { python3 -c "import json,sys; d=json.load(sys.stdin); print($1)"; }
login admin
python3 -c "import json,sys; d=json.load(open(sys.argv[1])); sys.exit(0 if 'tenants' in d else 1)" $T/admin.me 2>/dev/null || { echo "Accesso di admin@demo.test non riuscito su $B: controlla REGIA_DEV_PASSWORD (va scritta la password vera, non «…»). Risposta: $(head -c 200 $T/admin.me)" >&2; exit 1; }
TEN=$(py "next(t['tenant_id'] for t in d['tenants'] if t['slug']=='$S')" < $T/admin.me)
call admin POST /api/v1/me/tenant "{\"tenant_id\":\"$TEN\"}" > /dev/null
ME=$(call admin GET /api/v1/me | py 'd["active_tenant"]["member_id"]')

# Avanza di n passi lungo la prima transizione in avanti che il processo ammette (senza gate che
# bloccano né commento obbligatorio); si ferma prima se non ce ne sono.
avanza() {
  local id=$1 n=$2 to
  for _ in $(seq 1 "$n"); do
    to=$(call admin GET /api/v1/elements/$id | py 'next((x["to"] for x in d.get("transitions") or [] if x.get("forward") and not x.get("blocked") and not x.get("comment_required")), "")')
    [ -z "$to" ] && return 0
    call admin POST /api/v1/elements/$id/transitions "{\"to\":\"$to\"}" > /dev/null || return 0
  done
}

call admin POST /api/v1/teams "{\"name\":\"Sistemi centrali\",\"lead_id\":\"$ME\"}" > /dev/null
call admin POST /api/v1/architecture/applications/import '{"csv":"codice,nome,team,criticita\nCORE,Sistema centrale,Sistemi centrali,alta\nAPP,App clienti,Sistemi centrali,media\nDWH,Data warehouse,Sistemi centrali,bassa\n"}' > /dev/null

n=0
while IFS='|' read -r title desc lo hi passi; do
  n=$((n+1))
  ID=$(call admin POST /api/v1/demand/requests "{\"title\":\"$title\",\"description\":\"$desc\"}" | py 'd["id"]')
  call admin PATCH /api/v1/demand/requests/$ID "{\"estimate_low_cents\":$((lo*100000)),\"estimate_high_cents\":$((hi*100000))}" > /dev/null
  avanza "$ID" "$passi"
done <<'DATA'
Pagamenti istantanei nell'app clienti|Bonifici istantanei dall'app, con i nuovi limiti di importo.|60|90|3
Cruscotto dei rischi per la direzione|Indicatori di rischio dal data warehouse, aggiornati ogni giorno.|30|50|2
Rinnovo del sistema centrale|Sostituzione della piattaforma del sistema centrale in tre anni.|900|1400|1
DATA
echo "organizzazione $S: $n richieste di esempio, tre applicazioni"
rm -rf $T
