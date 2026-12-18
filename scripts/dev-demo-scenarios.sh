#!/usr/bin/env bash
# Azioni simulate nell'organizzazione «esempio» (solo sviluppo e prova): con il motore simulato del server di
# sviluppo (serve --dev) i pulsanti dei pannelli DevSecOps si possono provare senza chiamare nessun repository.
# Uso: scripts/dev-demo-scenarios.sh [url]  — dopo dev-seed.sh (lo richiama dev-demo-data.sh).
set -euo pipefail
B=${1:-http://127.0.0.1:8080}
PW=${REGIA_DEV_PASSWORD:-'prova-locale-2026!'}
python3 - "$B" "$PW" <<'PY'
import http.cookiejar, json, sys, urllib.error, urllib.request

base, pw = sys.argv[1], sys.argv[2]
web = urllib.request.build_opener(urllib.request.HTTPCookieProcessor(http.cookiejar.CookieJar()))

def call(method, path, body=None):
    r = urllib.request.Request(base + path, method=method, data=None if body is None else json.dumps(body).encode(), headers={"Content-Type": "application/json"})
    try:
        with web.open(r) as x:
            raw = x.read()
            return json.loads(raw) if raw else {}
    except urllib.error.HTTPError as e:
        sys.exit(f"{method} {path}: HTTP {e.code} {e.read()[:300]!r}")

me = call("POST", "/api/v1/auth/login", {"email": "admin@demo.test", "password": pw})
tenant = next((t["tenant_id"] for t in me["tenants"] if t["slug"] == "esempio"), None)
if not tenant:
    sys.exit("Organizzazione «esempio» assente: salto")
call("POST", "/api/v1/me/tenant", {"tenant_id": tenant})
OPS = "/api/v1/devsecops/ops"
cat = call("GET", OPS + "/catalog")
if "simulated" not in cat["engines"]:
    print("Motore simulato assente: niente azioni di prova")
    sys.exit(0)
known = {a["kind"] for a in cat["items"]}
for kind, name in [("rescan", "Rilancia l'analisi"), ("prepare_fix", "Prepara la correzione"), ("renovate", "Aggiornamenti con Renovate"), ("rerun", "Rilancia la pipeline"),
                   ("rebuild_image", "Ricostruisci l'immagine"), ("close_update", "Chiudi la proposta"), ("merge_update", "Unisci la proposta"),
                   ("prepare_release", "Prepara il rilascio"), ("remove_environment", "Spegni l'ambiente")]:
    if kind in known:
        continue
    a = call("POST", OPS + "/catalog", {"kind": kind, "name": name, "engine": "simulated", "workflow": f".regia/{kind}.yml", "ref": "main", "trigger_token": "credenziale-di-avvio-dimostrativa"})
    a = call("PATCH", OPS + "/catalog/" + a["id"], {"enabled": True})
    a = call("POST", OPS + "/catalog/" + a["id"] + "/check")
    for sha in sorted({f["sha"] for f in a["files"] if f["sha"] and not f["approved"]}):
        call("POST", OPS + "/catalog/" + a["id"] + "/approve", {"sha": sha, "note": "Azione simulata: non chiama nessun repository."})
print("Azioni simulate pronte nell'organizzazione «esempio».")

# Rilasci pianificati con data e ora (L26): il calendario dei rilasci ha qualcosa da mostrare. Una seconda
# esecuzione non li duplica (il server rifiuta lo stesso rilascio pianificato due volte).
import datetime
apps = call("GET", "/api/v1/devsecops/releases").get("applications", [])[:3]
oggi = datetime.datetime.now(datetime.timezone.utc).replace(hour=19, minute=0, second=0, microsecond=0)
for i, app in enumerate(apps):
    inizio = oggi + datetime.timedelta(days=2 + 3 * i)
    corpo = {"version": f"{i + 5}.0.0-prossima", "application": app["key"], "planned_for": inizio.date().isoformat(),
             "window_start": inizio.isoformat().replace("+00:00", "Z"), "window_end": (inizio + datetime.timedelta(hours=3)).isoformat().replace("+00:00", "Z")}
    r = urllib.request.Request(base + "/api/v1/devsecops/release-plans", method="POST", data=json.dumps(corpo).encode(), headers={"Content-Type": "application/json"})
    try:
        web.open(r).read()
    except urllib.error.HTTPError as e:
        if e.code not in (409, 422):
            sys.exit(f"POST release-plans: HTTP {e.code} {e.read()[:300]!r}")
PY
