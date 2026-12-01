#!/usr/bin/env bash
# File cambiati dei commit demo (solo sviluppo e prova), per la regressione per rischio
# (docs/test-management.md): rimanda con l'API di push i commit già legati agli elementi da
# dev-demo-novita.sh, con percorso e righe dei file (mai il contenuto). Il push è idempotente:
# i collegamenti restano, si aggiungono solo i file. Alcuni file sono in comune fra il lavoro
# recente e le story verificate dai casi demo (accesso con SPID, contratti), così «Proponi la
# regressione» nel ciclo dell'area riservata ha qualcosa da dire.
# Uso: scripts/dev-demo-file-cambiati.sh [url]  — lo richiama dev-demo-novita.sh alla fine.
set -euo pipefail
B=${1:-http://127.0.0.1:8080}
PW=${REGIA_DEV_PASSWORD:-'prova-locale-2026!'}
python3 - "$B" "$PW" <<'PY'
import http.cookiejar, json, sys, urllib.error, urllib.parse, urllib.request

base, pw = sys.argv[1], sys.argv[2]
jar = http.cookiejar.CookieJar()
web = urllib.request.build_opener(urllib.request.HTTPCookieProcessor(jar))


def api(method, path, body=None):
    req = urllib.request.Request(base + path, method=method, data=json.dumps(body).encode() if body is not None else None,
                                 headers={"Content-Type": "application/json"})
    try:
        with web.open(req) as r:
            raw = r.read()
            return json.loads(raw) if raw else {}
    except urllib.error.HTTPError as e:
        print(f"ATTENZIONE: {method} {path} ha risposto HTTP {e.code}: {e.read()[:300]!r}", file=sys.stderr)
        return {}


me = api("POST", "/api/v1/auth/login", {"email": "admin@demo.test", "password": pw})
demo = next((t["tenant_id"] for t in me.get("tenants") or [] if t["slug"] == "demo"), None)
if not demo:
    print("File cambiati: tenant demo assente, salto.")
    sys.exit(0)
api("POST", "/api/v1/me/tenant", {"tenant_id": demo})


def key_of(title):
    # Fra virgolette: i due punti del titolo («API contratti: …») non diventano un campo.
    items = api("GET", "/api/v1/elements?limit=20&q=" + urllib.parse.quote(f'"{title}"')).get("items") or []
    return next((e["key"] for e in items if e.get("title") == title), None)


# Titolo dell'elemento → file cambiati dai suoi commit (percorso, righe aggiunte, righe tolte).
# src/http/client.ts e src/documenti/nome-file.ts sono in comune fra lavoro vecchio e recente.
FILES = {
    "Accesso con SPID e CIE": [("src/auth/spid.ts", 140, 0), ("src/auth/sessione.ts", 38, 6), ("src/http/client.ts", 12, 3)],
    "Elenco dei contratti con filtri": [("src/contratti/Elenco.tsx", 96, 10), ("src/contratti/filtri.ts", 54, 0), ("src/documenti/nome-file.ts", 8, 2)],
    "Scarico delle fatture in PDF": [("src/fatture/Scarico.tsx", 61, 4), ("src/documenti/nome-file.ts", 14, 5)],
    "Pagina dei ticket di assistenza": [("src/ticket/Elenco.tsx", 120, 0), ("src/ticket/Dettaglio.tsx", 75, 0), ("src/http/client.ts", 4, 1)],
    "Il logout non chiude la sessione su Safari": [("src/auth/sessione.ts", 9, 4), ("src/auth/logout.ts", 6, 1)],
    "Date dei contratti nel fuso sbagliato": [("src/contratti/date.ts", 22, 9), ("src/contratti/Elenco.tsx", 3, 3)],
    "API contratti: paginazione a cursore": [("internal/contratti/elenco.go", 70, 25), ("internal/paginazione/cursore.go", 88, 0)],
    "API fatture: download firmato": [("internal/fatture/download.go", 45, 12)],
    "Timeout sulle anagrafiche con più di 500 contratti": [("internal/anagrafiche/query.go", 18, 7), ("internal/contratti/elenco.go", 6, 2)],
}

by_service = {}  # servizio → {sha: commit}
for title, files in FILES.items():
    key = key_of(title)
    if not key:
        continue
    for c in api("GET", f"/api/v1/elements/{key}/commits").get("commits") or []:
        svc = (c.get("repository") or "").rsplit("/", 1)[-1]
        if not svc:
            continue
        commit = by_service.setdefault((svc, c["repository"]), {}).setdefault(c["sha"], {
            "sha": c["sha"], "message": c["title"] + " " + key, "author": c.get("author", ""), "at": c["at"], "url": c.get("url", ""),
            "files": []})
        have = {f["path"] for f in commit["files"]}
        commit["files"] += [{"path": p, "status": "modified", "additions": a, "deletions": d} for p, a, d in files if p not in have]

total = 0
for (svc, repo), commits in by_service.items():
    r = api("POST", "/api/v1/devsecops/commits", {"format": "regia.devsecops/v1", "service": {"name": svc, "repository": repo},
                                                 "commits": list(commits.values())})
    total += sum(len(c["files"]) for c in commits.values())
print(f"File cambiati dei commit demo: {total} file su {sum(len(c) for c in by_service.values())} commit.")
PY
