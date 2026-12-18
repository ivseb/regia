#!/usr/bin/env bash
# Gestione dei test di esempio nel tenant "demo" (docs/development/test-management.md; solo sviluppo
# e prova): accende e prepara il modulo, crea le cartelle del piano dei test nello spazio WEB e
# alcuni casi con i passi, collegati alle story dell'area riservata (che ricevono i criteri di
# accettazione), e un ciclo di regressione.
# Uso: scripts/dev-demo-test.sh [url]  — dopo dev-demo-work.sh (lo richiama dev-demo-data.sh).
set -euo pipefail
B=${1:-http://127.0.0.1:8080}; PW=${REGIA_DEV_PASSWORD:-'prova-locale-2026!'}; T=$(mktemp -d)
login() { curl -s -c $T/$1 -H 'Content-Type: application/json' -d "{\"email\":\"$1@demo.test\",\"password\":\"$PW\"}" $B/api/v1/auth/login > $T/$1.me; }
call() { local who=$1 m=$2 p=$3 body=${4:-} o=$T/.risposta c; if [ -n "$body" ]; then c=$(curl -s -o $o -w '%{http_code}' -b $T/$who -X $m -H 'Content-Type: application/json' -d "$body" "$B$p"); else c=$(curl -s -o $o -w '%{http_code}' -b $T/$who -X $m "$B$p"); fi; [ "$c" -lt 400 ] 2>/dev/null || echo "ATTENZIONE: $m $p ha risposto HTTP $c: $(head -c 300 $o)" >&2; cat $o; }
py() { python3 -c "import json,sys; d=json.load(sys.stdin); print($1)"; }
login admin
DEMO=$(py 'next(t["tenant_id"] for t in d["tenants"] if t["slug"]=="demo")' < $T/admin.me)
call admin POST /api/v1/me/tenant "{\"tenant_id\":\"$DEMO\"}" > /dev/null

# Il modulo parte spento: accenderlo lo prepara (tipo, processo, ruoli, relazione «verifica»).
call admin PUT /api/v1/tenant/modules '{"modules":{"testing":true}}' > /dev/null

folder() { call admin POST /api/v1/testing/folders "{\"space\":\"WEB\",\"name\":\"$1\"${2:+,\"parent_id\":\"$2\"}}" | py 'd.get("id","")'; }
F_AREA=$(folder "Area riservata"); F_ACC=$(folder "Accesso" "$F_AREA"); F_CON=$(folder "Contratti" "$F_AREA"); F_API=$(folder "API")
# Le story dell'accesso con SPID e dei contratti (dev-demo-work.sh), per la copertura, con i
# criteri di accettazione (campo Markdown, letto anche dai casi di test proposti dall'AI).
story_key() { call admin GET "/api/v1/elements?q=$(python3 -c 'import sys,urllib.parse; print(urllib.parse.quote(sys.argv[1]))' "$1")&limit=20" | py 'next((e["key"] for e in d.get("items") or [] if e.get("type")=="story"), "")'; }
criteri() {
  [ -z "$1" ] && return 0
  local el id ver; el=$(call admin GET /api/v1/elements/$1); id=$(echo "$el" | py 'd["element"]["id"]'); ver=$(echo "$el" | py 'd["element"]["version"]')
  # Un lavoro chiuso non si modifica: lo si riapre per scrivere i criteri e lo si richiude com'era.
  local closed="" back=""
  if [ "$(echo "$el" | py 'd["element"]["state_category"] in ("done","cancelled")')" = "True" ]; then
    closed=$(echo "$el" | py 'd["element"]["state"]'); back=$(echo "$el" | py 'next((t["to"] for t in d["transitions"] if not t["forward"]), "")')
    [ -z "$back" ] && return 0
    call admin POST /api/v1/elements/$id/transitions "{\"to\":\"$back\"}" > /dev/null
    ver=$(call admin GET /api/v1/elements/$1 | py 'd["element"]["version"]')
  fi
  call admin PATCH /api/v1/elements/$id "{\"version\":$ver,\"fields\":{\"criteri_accettazione\":$(python3 -c 'import json,sys; print(json.dumps(sys.argv[1]))' "$2")}}" > /dev/null
  [ -n "$closed" ] && call admin POST /api/v1/elements/$id/transitions "{\"to\":\"$closed\"}" > /dev/null
  return 0
}
STORY=$(story_key "SPID"); CONTRATTI=$(story_key "Elenco dei contratti con filtri")
criteri "$STORY" "- Con SPID di livello 2 il cliente entra nell'area riservata con il proprio nome in alto
- Con CIE l'accesso funziona allo stesso modo
- Annullando l'accesso dal gestore si torna alla pagina di partenza, senza errori
- L'uscita chiude anche la sessione SPID"
criteri "$CONTRATTI" "- I contratti si filtrano per stato (attivo, sospeso, chiuso) e per scadenza
- I filtri restano scelti tornando all'elenco
- Senza contratti compare un messaggio, non una tabella vuota
- La data di firma è nel fuso orario del cliente"
VER=""; [ -n "$STORY" ] && VER=",\"verifies\":[\"$STORY\"]"
VER2=""; [ -n "$CONTRATTI" ] && VER2=",\"verifies\":[\"$CONTRATTI\"]"
call admin POST /api/v1/testing/cases "{\"space\":\"WEB\",\"folder_id\":\"$F_ACC\",\"title\":\"Accesso con SPID all'area riservata\",\"preconditions\":\"Cliente con identità SPID di livello 2\"$VER,
  \"steps\":[{\"action\":\"Apri la pagina di accesso e scegli «Entra con SPID»\",\"expected\":\"Compare l'elenco dei gestori\"},
             {\"action\":\"Scegli il gestore e autenticati\",\"expected\":\"Torni all'area riservata con il tuo nome in alto\",\"data\":\"utente di prova del gestore\"},
             {\"action\":\"Esci\",\"expected\":\"La sessione si chiude e torni alla pagina pubblica\"}]}" > /dev/null
call admin POST /api/v1/testing/cases "{\"space\":\"WEB\",\"folder_id\":\"$F_ACC\",\"title\":\"Password scaduta: rinnovo obbligatorio\",
  \"steps\":[{\"action\":\"Accedi con un utente con la password scaduta\",\"expected\":\"Si apre il cambio password\"},
             {\"action\":\"Inserisci una password nuova conforme\",\"expected\":\"Accesso riuscito\"}]}" > /dev/null
call admin POST /api/v1/testing/cases "{\"space\":\"WEB\",\"folder_id\":\"$F_CON\",\"title\":\"Download del contratto firmato in PDF\"$VER2,
  \"steps\":[{\"action\":\"Apri «I miei contratti»\",\"expected\":\"Compare l'elenco con la data di firma\"},
             {\"action\":\"Scarica il primo contratto\",\"expected\":\"Si scarica un PDF firmato digitalmente\"}]}" > /dev/null
call admin POST /api/v1/testing/cases "{\"space\":\"WEB\",\"folder_id\":\"$F_API\",\"title\":\"API contratti: elenco per cliente\",\"kind\":\"automated\",\"automation_key\":\"it.esempio.contratti.ContrattiApiTest.elencoPerCliente\"}" > /dev/null

# Un ciclo di regressione dell'area riservata, assegnato all'amministratore.
ADMIN=$(py 'd["active_tenant"]["member_id"]' < $T/admin.me 2>/dev/null || true)
[ -z "$ADMIN" ] && ADMIN=$(call admin GET /api/v1/me | py 'd["active_tenant"]["member_id"]')
START=$(python3 -c "import datetime; print(datetime.date.today().isoformat())")
END=$(python3 -c "import datetime; print((datetime.date.today()+datetime.timedelta(days=10)).isoformat())")
CYCLE=$(call admin POST /api/v1/testing/cycles "{\"name\":\"Regressione area riservata 3.2\",\"application\":\"WEB-AR\",\"version\":\"3.2.0\",\"environment\":\"collaudo\",\"starts_on\":\"$START\",\"ends_on\":\"$END\"}" | py 'd.get("id","")')
if [ -n "$CYCLE" ]; then
  call admin POST /api/v1/testing/cycles/$CYCLE/items "{\"folder\":\"$F_AREA\",\"deep\":true,\"assignee\":\"$ADMIN\"}" > /dev/null
  # Due esecuzioni, così il ciclo mostra l'avanzamento: il primo caso superato, il secondo fallito
  # al secondo passo con il bug creato dal passo (collegato al ciclo).
  ITEMS=$(call admin GET /api/v1/testing/cycles/$CYCLE | py '" ".join(i["id"]+":"+str(i["steps"]) for i in d["items"][:2])')
  K=0
  for it in $ITEMS; do
    K=$((K+1)); IID=${it%%:*}; NS=${it##*:}
    RUN=$(call admin POST /api/v1/testing/items/$IID/runs | py 'd.get("id","")')
    [ -z "$RUN" ] && continue
    for n in $(seq 1 "$NS"); do
      if [ $K -eq 2 ] && [ $n -eq 2 ]; then
        call admin PUT /api/v1/testing/runs/$RUN/steps/$n '{"status":"failed","actual":"Dopo il rinnovo la pagina torna al login invece che all area riservata."}' > /dev/null
        call admin POST /api/v1/testing/runs/$RUN/steps/$n/bug '{"space":"WEB","title":"Dopo il rinnovo della password si torna al login","priority":"Alta"}' > /dev/null
      else
        call admin PUT /api/v1/testing/runs/$RUN/steps/$n '{"status":"passed"}' > /dev/null
      fi
    done
    call admin POST /api/v1/testing/runs/$RUN/finish '{}' > /dev/null
  done
fi

N=$(call admin GET "/api/v1/testing/plan?space=WEB" | py 'd["total"]')
echo "gestione dei test di esempio pronta: $N casi in /test"
rm -rf $T
