#!/usr/bin/env bash
# Dati DevSecOps di esempio nel tenant "demo" (piano, passo 21; solo sviluppo e prova).
# Una pipeline immaginaria invia con un token API (permesso devsecops.write), come farebbe
# uno step curl in CI: servizi delle applicazioni del catalogo demo, esiti dei controlli,
# rilasci con il numero di change (alcuni collegati al portale B2B, uno provvisorio poi
# definitivo), deploy in staging e preprod, SBOM CycloneDX e SPDX piccole, report delle
# vulnerabilità (identificativi realistici ma inventati), uno storico di sei settimane e i
# resoconti delle correzioni giudicate, le operazioni fuori produzione, Renovate e due campagne.
# Due servizi sono solo censiti: non ancora sulla pipeline.
# Uso: scripts/dev-demo-devsecops.sh [url]  — dopo dev-demo-architecture.sh e dev-demo-requirements.sh
# (lo richiama dev-demo-data.sh).
set -euo pipefail
B=${1:-http://127.0.0.1:8080}
PW=${REGIA_DEV_PASSWORD:-'prova-locale-2026!'}
python3 - "$B" "$PW" <<'PY'
import datetime as dt, http.cookiejar, json, sys, urllib.parse, urllib.request

base, pw = sys.argv[1], sys.argv[2]
jar = http.cookiejar.CookieJar()
web = urllib.request.build_opener(urllib.request.HTTPCookieProcessor(jar))

def call(method, path, body=None, token=None, ok=(200, 201, 202, 204)):
    data = None if body is None else json.dumps(body).encode()
    req = urllib.request.Request(base + path, data=data, method=method)
    if body is not None:
        req.add_header("Content-Type", "application/json")
    opener = web
    if token:
        req.add_header("Authorization", "Bearer " + token)
        opener = urllib.request.build_opener()
    try:
        with opener.open(req) as r:
            raw = r.read()
            return json.loads(raw) if raw else {}
    except urllib.error.HTTPError as e:
        detail = e.read().decode(errors="replace")
        if e.code in ok:
            return json.loads(detail) if detail else {}
        raise SystemExit(f"{method} {path}: {e.code} {detail}")

me = call("POST", "/api/v1/auth/login", {"email": "admin@demo.test", "password": pw})
demo = next(t["tenant_id"] for t in me["tenants"] if t["slug"] == "demo")
call("POST", "/api/v1/me/tenant", {"tenant_id": demo})
tok = call("POST", "/api/v1/me/tokens", {"name": "Pipeline demo (DevSecOps)", "expires_in_days": 30, "scopes": ["devsecops.write"]})["token"]

def push(kind, payload):
    payload = dict(payload, format="regia.devsecops/v1")
    return call("POST", "/api/v1/devsecops/" + kind, payload, token=tok).get("result", {})

def q(text):
    return call("GET", "/api/v1/elements?q=" + urllib.parse.quote(text))["items"]

b2b = q("tipo: business_request portale clienti B2B")
b2b = b2b[0]["key"] if b2b else "CHG0041007"
dora = q("tipo: business_request registro delle informazioni")
dora = dora[0]["key"] if dora else "CHG0041011"

now = dt.datetime.now(dt.timezone.utc).replace(microsecond=0)
def at(days, hour=10):
    # Mai nel futuro: di mattina presto «oggi alle 7» verrebbe mostrato come «tra un'ora».
    when = min((now - dt.timedelta(days=days)).replace(hour=hour, minute=0, second=0), now - dt.timedelta(minutes=5))
    return when.isoformat().replace("+00:00", "Z")

# servizio, applicazione (codice), repository, componenti (nome, versione, ecosistema)
services = {
    "area-clienti-web": ("WEB-AR", "digitale/area-clienti-web", [("react", "18.3.1", "npm"), ("vite", "5.4.8", "npm"), ("nginx", "1.25.4", "deb"), ("node", "18.20.4", "generic")]),
    "clienti-api": ("API-CLI", "digitale/clienti-api", [("spring-boot", "3.2.5", "maven"), ("jackson-databind", "2.17.0", "maven"), ("openjdk", "21.0.3", "generic"), ("libssl3", "3.0.13", "deb")]),
    "clienti-worker": ("API-CLI", "digitale/clienti-worker", [("celery", "5.3.6", "pypi"), ("requests", "2.31.0", "pypi"), ("python", "3.9.19", "generic")]),
    "pagamenti-gateway": ("PAY", "pagamenti/gateway", [("express", "4.19.2", "npm"), ("jsonwebtoken", "9.0.2", "npm"), ("node", "20.15.1", "generic"), ("zlib1g", "1.2.13", "deb")]),
    "identity-broker": ("IAM", "piattaforma/identity-broker", [("keycloak-core", "24.0.5", "maven"), ("openjdk", "17.0.11", "generic")]),
    "app-mobile-bff": ("APP-MOB", "mobile/bff", [("fastify", "4.28.1", "npm"), ("node", "22.4.1", "generic")]),
    "dwh-etl": ("DWH", "dati/dwh-etl", [("pandas", "2.2.2", "pypi"), ("sqlalchemy", "2.0.31", "pypi"), ("python", "3.11.9", "generic")]),
    "cruscotti-web": ("BI", "dati/cruscotti-web", [("vue", "3.4.31", "npm"), ("nginx", "1.27.0", "deb")]),
    "fornitori-portale": ("FORN", "acquisti/portale-fornitori", [("django", "5.0.7", "pypi"), ("python", "3.12.4", "generic")]),
}
purl = lambda n, v, e: f"pkg:{'deb/debian' if e == 'deb' else e}/{n}@{v}"

# Vulnerabilità inventate: (id, pacchetto, severità, corretta in, strato)
cves = {
    "clienti-api": [("CVE-2026-41201", "jackson-databind", "high", "2.17.2", "app"), ("CVE-2026-40877", "libssl3", "critical", "3.0.14", "image")],
    "pagamenti-gateway": [("CVE-2026-42118", "jsonwebtoken", "critical", "9.0.3", "app"), ("GHSA-4q7m-9vxc-2hfj", "express", "medium", "", "app"), ("CVE-2026-39940", "zlib1g", "high", "", "image")],
    "area-clienti-web": [("CVE-2026-38812", "nginx", "medium", "1.25.5", "image")],
    "clienti-worker": [("CVE-2026-40311", "requests", "high", "2.32.0", "app")],
    "dwh-etl": [("CVE-2026-37755", "sqlalchemy", "low", "", "app")],
}
# Una critica in più comparsa nell'ultima settimana sull'identity broker (il confronto a 7 giorni la mostra).
new_today = {"identity-broker": [("CVE-2026-43390", "keycloak-core", "critical", "24.0.6", "app")]}

def checks(secrets="passed", cves_out="passed", test="passed", image=None, skip=None):
    out = [{"name": "test", "mode": "block", "outcome": test, "summary": "unit e integrazione"},
           {"name": "secrets", "mode": "block", "outcome": secrets},
           {"name": "cves", "mode": "block", "outcome": cves_out},
           {"name": "lint", "mode": "warn", "outcome": "passed"}]
    if image:
        c = {"name": "image", "mode": "block", "outcome": image}
        if skip:
            c["skip"] = {"by": skip, "reason": "CVE dell'immagine base senza correzione disponibile: deroga in corso"}
        out.append(c)
    return out

def summary(svc):
    vs = cves.get(svc, [])
    return {"critical": sum(v[2] == "critical" for v in vs), "high": sum(v[2] == "high" for v in vs),
            "medium": sum(v[2] == "medium" for v in vs), "low": sum(v[2] == "low" for v in vs),
            "fixable_critical": sum(v[2] == "critical" and bool(v[3]) for v in vs), "fixable_high": sum(v[2] == "high" and bool(v[3]) for v in vs)}

# Segnali di sfruttamento (come li dà grype): nel catalogo KEV e probabilità EPSS.
intel = {"CVE-2026-42118": (True, 0.94), "CVE-2026-43390": (True, 0.71), "CVE-2026-40877": (False, 0.31), "CVE-2026-41201": (False, 0.04)}

def vulns(svc, comps, extra=()):
    ver = {n: v for n, v, _ in comps}
    eco = {n: e for n, _, e in comps}
    out = []
    for vid, pkg, sev, fix, layer in list(cves.get(svc, [])) + list(extra):
        v = {"id": vid, "package": pkg, "version": ver.get(pkg, ""), "purl": purl(pkg, ver.get(pkg, ""), eco.get(pkg, "generic")),
             "fixed_in": fix, "severity": sev, "layer": layer, "url": f"https://vulnerabilita.example.test/{vid}"}
        if vid in intel:
            v["exploited"], v["epss"] = intel[vid]
        out.append(v)
    return out

people = [("Giulia Neri", "Paolo Conti"), ("Marco Ferri", "Laura Gatti"), ("Sara Riva", "Paolo Conti"), ("Luca Moretti", "Elena Sala")]

# Storico: rilasci in produzione (giorni fa, versione, change), più staging e preprod avanti.
history = {
    "area-clienti-web": [(41, "3.7.0", b2b), (27, "3.8.0", b2b), (12, "3.9.0", b2b)],
    "clienti-api": [(38, "5.2.0", "CHG0041002"), (20, "5.3.0", b2b), (6, "5.3.1", b2b)],
    "clienti-worker": [(35, "1.12.0", "CHG0041002"), (15, "1.13.0", "CHG0041019")],
    "pagamenti-gateway": [(40, "2.4.0", "CHG0040977"), (22, "2.5.0", "TMP-7731"), (9, "2.5.1", "CHG0041044")],
    "identity-broker": [(33, "24.0.4-1", "CHG0041012"), (17, "24.0.5-1", dora)],
    "app-mobile-bff": [(30, "0.18.0", "CHG0041015"), (4, "0.19.0", "CHG0041051")],
    "dwh-etl": [(128, "7.1.0", "CHG0039120")],
    "cruscotti-web": [(25, "1.4.2", "CHG0041021")],
    "fornitori-portale": [(37, "2.0.0", dora), (11, "2.1.0", dora)],
}
ahead = {"area-clienti-web": [("staging", "3.10.0-rc.2", 2, "succeeded"), ("preprod", "3.10.0-rc.1", 3, "succeeded")],
         "clienti-api": [("staging", "5.4.0-rc.1", 1, "running")],
         "pagamenti-gateway": [("staging", "2.6.0-rc.1", 2, "failed"), ("preprod", "2.5.1", 9, "succeeded")],
         "app-mobile-bff": [("staging", "0.20.0-rc.1", 1, "succeeded")]}

count = 0
for i, (svc, (app, repo, comps)) in enumerate(services.items()):
    service = {"name": svc, "repository": repo, "provider": "github", "url": f"https://git.example.test/{repo}", "application": app}
    for j, (days, version, change) in enumerate(history[svc]):
        last = j == len(history[svc]) - 1
        commit = f"{(i * 7919 + j * 104729) % 16**12:012x}{'ab' * 14}"
        req_by, appr_by = people[(i + j) % len(people)]
        if svc == "pagamenti-gateway" and last:
            chk = checks(image="failed", skip="Laura Gatti")
        elif svc == "clienti-worker" and last:
            chk = checks(cves_out="failed")
        else:
            chk = checks()
        push("check-runs", {"service": service, "commit": commit, "ref": "main", "run_id": f"{9000 + i * 10 + j}", "verdict": "passed",
                            "checks": chk, "at": at(days, 8)})
        comps_v = [(n, v, e) for n, v, e in comps]
        doc = {"bomFormat": "CycloneDX", "specVersion": "1.5", "components": [
            {"type": "application" if e == "generic" else "library", "name": n, "version": v, "purl": purl(n, v, e)} for n, v, e in comps_v]}
        if svc in ("fornitori-portale", "dwh-etl"):
            # Queste pipeline producono SPDX.
            push("sboms", {"service": service, "version": version, "document": {"spdxVersion": "SPDX-2.3", "packages": [
                {"name": n, "versionInfo": v, "licenseConcluded": "NOASSERTION",
                 "externalRefs": [{"referenceCategory": "PACKAGE-MANAGER", "referenceType": "purl", "referenceLocator": purl(n, v, e)}]} for n, v, e in comps_v]}})
        else:
            push("sboms", {"service": service, "version": version, "digest": f"sha256:{commit}{commit[:4]}", "document": doc})
        push("vuln-reports", {"service": service, "version": version, "scanner": "grype", "scanned_at": at(days, 8), "vulnerabilities": vulns(svc, comps)})
        aliases = ["TMP-7731"] if change == "CHG0041044" else []
        rel = push("releases", {"service": service, "version": version, "commit": commit, "image": f"registry.example.test/{repo}:{version}",
                                "digest": f"sha256:{commit}{commit[:4]}", "environment": "prod", "change_number": change, "change_aliases": aliases,
                                "change_title": "Rilascio " + version, "requested_by": req_by, "approved_by": appr_by, "approved_at": at(days, 9),
                                "release_url": f"https://git.example.test/{repo}/releases/{version}", "at": at(days, 10),
                                "cves_at_release": summary(svc), "checks": chk})
        count += 1
        if last:
            # Scansione giornaliera della versione in produzione: oggi.
            push("vuln-reports", {"service": service, "version": version, "scanner": "trivy", "scanned_at": at(0, 4),
                                  "vulnerabilities": vulns(svc, comps, new_today.get(svc, ()))})
    for env, version, days, status in ahead.get(svc, []):
        push("deployments", {"service": service, "environment": env, "version": version, "status": status, "at": at(days, 15),
                             "source": "gitops", "external_ref": f"argocd/{svc}-{env}/{version}"})

# Servizi censiti ma non ancora sulla pipeline (dall'interfaccia, sessione di un architetto o dell'amministratore).
for name, app in (("pagamenti-riconciliazione", "PAY"), ("dwh-legacy-batch", "DWH")):
    call("POST", "/api/v1/devsecops/services", {"format": "regia.devsecops/v1", "name": name, "application": app, "repository": "legacy/" + name})

# Correzioni giudicate (passo 3): il correttore del CI manda il resoconto di ogni tentativo e
# Regia lo trasforma in un verdetto. Una verde (aggiornamento diretto, prove invariate), una
# rossa da firmare (forzatura di una dipendenza indiretta con meno prove), una unita con la
# forzatura ancora nei file (debito da togliere) e una ritirata perché ha rotto il proxy.
# Lo stesso ref aggiorna lo stesso tentativo: si può rilanciare.
def svc_of(name):
    app, repo, _ = services[name]
    return {"name": name, "repository": repo, "provider": "github", "url": f"https://git.example.test/{repo}", "application": app}
# Le versioni avanti negli ambienti di prova hanno le loro analisi: la rc di area-clienti-web in
# staging ha già corretto nginx ma porta una critica nuova su vite, che c'è anche in preprod; la
# 5.4.0-rc.1 di clienti-api in staging non è mai stata analizzata. In staging di pagamenti-gateway
# gira ancora la 2.5.1 perché il deploy della 2.6.0-rc.1 è fallito. Le analisi dei rami dicono cosa
# sta arrivando, fuori dai numeri degli ambienti.
vite_cve = ("CVE-2026-44021", "vite", "critical", "5.4.12", "app")
def scan_of(name, version, days, drop=(), extra=(), branch=""):
    comps = services[name][2]
    body = {"service": svc_of(name), "version": version, "scanner": "grype", "scanned_at": at(days, 7),
            "vulnerabilities": [v for v in vulns(name, comps, extra) if v["id"] not in drop]}
    if branch:
        body["branch"] = branch
    push("vuln-reports", body)
scan_of("area-clienti-web", "3.10.0-rc.2", 2, drop=("CVE-2026-38812",), extra=(vite_cve,))
scan_of("area-clienti-web", "3.10.0-rc.1", 3, extra=(vite_cve,))
scan_of("app-mobile-bff", "0.20.0-rc.1", 1, extra=(("CVE-2026-44107", "fastify", "high", "4.28.2", "app"),))
push("deployments", {"service": svc_of("pagamenti-gateway"), "environment": "staging", "version": "2.5.1", "status": "succeeded", "at": at(9, 14),
                     "source": "gitops", "external_ref": "argocd/pagamenti-gateway-staging/2.5.1"})
scan_of("area-clienti-web", "3.11.0-alpha.4", 0, drop=("CVE-2026-38812",), branch="develop")
scan_of("pagamenti-gateway", "2.6.0-rc.2", 0, drop=("CVE-2026-42118",), branch="release/2.6")
scan_of("clienti-api", "5.5.0-alpha.2", 1, drop=("CVE-2026-40877",), branch="develop")
# Un ramo di funzionalità: non è duraturo, quindi resta fuori dalla matrice (Prepara → Ambienti e rami).
scan_of("clienti-api", "5.5.0-feat.1", 1, drop=("CVE-2026-40877",), branch="feature/export-csv")
# Il sito della documentazione pubblicato su GitHub Pages: un ambiente che non è applicativo, che
# Prepara propone di ignorare.
push("deployments", {"service": svc_of("area-clienti-web"), "environment": "github-pages", "version": "docs-2026.11", "status": "succeeded",
                     "at": at(4, 11), "source": "pipeline"})

def fix(name, ref, **kw):
    return push("fix-attempts", dict(kw, service=svc_of(name), ref=ref, engine="correttore CI",
                                     url=f"https://git.example.test/{services[name][1]}/pull/{sum(map(ord, ref)) % 900 + 100}", branch=ref))
fixes = [
    fix("clienti-api", "fix/cve-2026-41201", base_version="5.3.1", version="5.3.2", status="ready", at=at(1, 11),
        summary="Aggiornata jackson-databind alla 2.17.2 (stessa versione principale).",
        changes=[{"package": "jackson-databind", "from": "2.17.0", "to": "2.17.2", "strategy": "direct"}],
        checks=[{"name": "test", "before": "passed", "after": "passed"}, {"name": "cves", "before": "failed", "after": "passed"}],
        tests={"before": 412, "after": 414}, coverage={"before": 78.4, "after": 78.6}, code_changed={"files": 0, "lines": 0},
        fixed=["CVE-2026-41201"], overrides=[]),
    fix("pagamenti-gateway", "fix/ghsa-4q7m-9vxc-2hfj", base_version="2.5.1", version="2.6.0-rc.2", status="proposed", at=at(0, 7),
        summary="Forzata path-to-regexp alla 0.1.12 sotto express: la versione di express che la porta non è ancora uscita.",
        changes=[{"package": "path-to-regexp", "from": "0.1.7", "to": "0.1.12", "strategy": "override", "parent": "express"}],
        checks=[{"name": "test", "before": "passed", "after": "passed"}],
        tests={"before": 230, "after": 226}, coverage={"before": 81.2, "after": 80.9},
        fixed=["GHSA-4q7m-9vxc-2hfj"], overrides=["path-to-regexp"]),
    fix("clienti-worker", "fix/cve-2026-40311", base_version="1.13.0", version="1.13.1", status="merged", at=at(3, 16),
        summary="Forzata requests alla 2.32.0: celery fissa ancora la 2.31.",
        changes=[{"package": "requests", "from": "2.31.0", "to": "2.32.0", "strategy": "override", "parent": "celery"}],
        checks=[{"name": "test", "before": "passed", "after": "passed"}], tests={"before": 98, "after": 98},
        fixed=["CVE-2026-40311"], overrides=["requests"]),
    fix("area-clienti-web", "fix/cve-2026-38812", base_version="3.9.0", version="3.9.1", status="released", at=at(5, 10),
        summary="Immagine di base con nginx 1.25.5.",
        changes=[{"package": "nginx", "from": "1.25.4", "to": "1.25.5", "strategy": "base_image"}],
        checks=[{"name": "test", "before": "passed", "after": "passed"}], tests={"before": 64, "after": 64},
        fixed=["CVE-2026-38812"]),
]
withdrawn = call("POST", "/api/v1/devsecops/vuln/fixes/" + fixes[3]["id"] + "/withdraw",
                 {"note": "Con la nuova immagine il proxy rifiuta le intestazioni lunghe: tornati alla 3.9.0."}, ok=(200, 422))

# --- Operazioni fuori produzione (passo 4) -------------------------------------------------
# La rete in uscita della demo è chiusa: le azioni usano il motore simulato del server di
# sviluppo (serve --dev), che non chiama nessuno. «Prepara la correzione» è approvata;
# «Rilancia l'analisi» è ferma perché il suo file è cambiato (la revisione simulata) e aspetta
# la sicurezza. In cronologia: una in corso, una riuscita (stato dal CI), una fallita, una
# collegata al resoconto del correttore, una respinta verso la produzione, una respinta per
# il limite e una bloccata dal file cambiato. Rilanciare lo script riusa le azioni per nome.
def ops(method, path, body=None, ok=(200, 201, 202, 204)):
    return call(method, "/api/v1/devsecops/ops" + path, body, ok=ok)
def finding_of(cve):
    return call("GET", "/api/v1/devsecops/vuln/items?stage=all&q=" + urllib.parse.quote(cve))["items"][0]["id"]
def allowed(name, kind, workflow):
    known = {a["name"]: a for a in ops("GET", "/catalog")["items"]}
    a = known.get(name) or ops("POST", "/catalog", {"kind": kind, "name": name, "engine": "simulated", "workflow": workflow, "ref": "main",
                                                     "trigger_token": "credenziale-di-avvio-dimostrativa"})
    a = ops("PATCH", "/catalog/" + a["id"], {"revision": 1, "enabled": True})
    a = ops("POST", "/catalog/" + a["id"] + "/check")
    for sha in sorted({f["sha"] for f in a["files"] if f["sha"] and not f["approved"]}):
        a = ops("POST", "/catalog/" + a["id"] + "/approve", {"sha": sha, "note": "Workflow rivisto dalla sicurezza: solo scansione e ramo di correzione."})
    return a
def ask(body, ok=(200, 202)):
    return ops("POST", "/requests", body, ok=ok)
def ci_status(op, status, **kw):
    return call("POST", "/api/v1/devsecops/ops/requests/" + op["id"] + "/status", dict(kw, status=status), token=tok, ok=(200, 422))

def demo_ops():
    ops("PUT", "/settings", {"per_service_hour": 6, "per_tenant_hour": 60, "window_minutes": 30})
    rescan = allowed("Rilancia l'analisi", "rescan", ".github/workflows/regia-rescan.yml")
    allowed("Prepara la correzione", "prepare_fix", ".github/workflows/regia-fix.yml")
    ask({"kind": "prepare_fix", "finding": finding_of("CVE-2026-42118")})  # resta in corso
    ok_run = ask({"kind": "rescan", "service": "clienti-api"})
    ci_status(ok_run, "succeeded", url="https://git.example.test/digitale/clienti-api/actions/runs/7311")
    ko_run = ask({"kind": "rescan", "service": "dwh-etl"})
    ci_status(ko_run, "failed", url="https://git.example.test/dati/dwh-etl/actions/runs/7312", detail="Lo scanner non ha raggiunto il registro delle immagini.")
    linked = ask({"kind": "prepare_fix", "finding": finding_of("CVE-2026-43390")})
    if linked.get("expected_ref"):
        push("fix-attempts", {"service": svc_of("identity-broker"), "ref": linked["expected_ref"], "branch": linked["expected_ref"], "engine": "correttore CI",
                              "url": "https://git.example.test/piattaforma/identity-broker/pull/318", "base_version": "4.2.0", "version": "4.2.1",
                              "status": "proposed", "at": at(0, 9), "summary": "Aggiornata keycloak-core alla 24.0.6 (stessa versione principale).",
                              "changes": [{"package": "keycloak-core", "from": "24.0.5", "to": "24.0.6", "strategy": "direct"}],
                              "checks": [{"name": "test", "before": "passed", "after": "passed"}], "tests": {"before": 188, "after": 188},
                              "fixed": ["CVE-2026-43390"]})
    ask({"kind": "rescan", "service": "area-clienti-web", "environment": "prod"}, ok=(422,))
    # Il limite per servizio abbassato per un momento: la seconda richiesta su pagamenti-gateway è respinta.
    ops("PUT", "/settings", {"per_service_hour": 1, "per_tenant_hour": 60, "window_minutes": 30})
    ask({"kind": "rescan", "service": "pagamenti-gateway"}, ok=(200, 202, 422))
    ops("PUT", "/settings", {"per_service_hour": 6, "per_tenant_hour": 60, "window_minutes": 30})
    # Il file di «Rilancia l'analisi» cambia: la richiesta si blocca e l'azione aspetta la sicurezza.
    ops("PATCH", "/catalog/" + rescan["id"], {"revision": 2})
    ask({"kind": "rescan", "service": "cruscotti-web"}, ok=(200, 422))
    ops("POST", "/catalog/" + rescan["id"] + "/check")
    return ops("GET", "/requests?limit=1")["total"]

# Senza il motore simulato (server non di sviluppo) la demo delle operazioni si salta.
op_count = demo_ops() if "simulated" in ops("GET", "/catalog")["engines"] else 0

# --- BLOCCO passo 5: Renovate governato e campagne con ricette -------------------------------
# La politica di Renovate; il robot (dal CI, contratto neutro) manda gli aggiornamenti aperti del
# gateway pagamenti con il renovate.json attuale: uno tocca path-to-regexp, ferma per FX-2, uno
# introduce un override. Poi una CVE nuova su cookie in cinque servizi npm, compresa la libreria
# interna componenti-ui (a monte di area-clienti-web): una campagna in corso con stati diversi
# (correzione in corso, strada peggiore, aspetta il monte, rilasciata, non ci riguarda) e una chiusa.
# Si può rilanciare: le campagne già aperte sulla stessa CVE si saltano.
V = "/api/v1/devsecops/vuln"
call("PUT", V + "/config/renovate-policy", {
    "classes": {"low": {"min_release_age_days": 3, "automerge": "patch"}, "medium": {"min_release_age_days": 7, "automerge": "patch"},
                "high": {"min_release_age_days": 14, "automerge": "none"}, "critical": {"min_release_age_days": 21, "automerge": "none"}},
    "schedule": "weekdays_night", "timezone": "Europe/Rome", "group_non_major": True, "major_approval": True, "pr_limit": 5,
    "block_overrides": True, "lock_fixes": True})
push("dependency-updates", {"service": svc_of("pagamenti-gateway"), "engine": "renovate",
    "config": {"path": "renovate.json", "content": json.dumps({"extends": ["config:recommended"], "automerge": True, "prConcurrentLimit": 10}, indent=2)},
    "updates": [
        {"ref": "renovate/path-to-regexp-0.x", "title": "Aggiorna path-to-regexp alla 0.1.10", "update_type": "patch", "opened_at": at(2, 3),
         "url": "https://git.example.test/pagamenti/gateway/pull/412", "packages": [{"name": "path-to-regexp", "from": "0.1.7", "to": "0.1.10", "dep_type": "dependencies"}]},
        {"ref": "renovate/cookie-override", "title": "Forza cookie alla 0.7.1 negli overrides", "update_type": "pin", "opened_at": at(6, 3), "override": True,
         "url": "https://git.example.test/pagamenti/gateway/pull/398", "packages": [{"name": "cookie", "from": "0.6.0", "to": "0.7.1", "dep_type": "overrides"}]},
        {"ref": "renovate/jsonwebtoken-9.x", "title": "Aggiorna jsonwebtoken alla 9.0.3", "update_type": "patch", "opened_at": at(4, 3),
         "url": "https://git.example.test/pagamenti/gateway/pull/405", "packages": [{"name": "jsonwebtoken", "from": "9.0.2", "to": "9.0.3"}]},
        {"ref": "renovate/node-22.x", "title": "Aggiorna node alla 22", "update_type": "major", "opened_at": at(12, 3),
         "packages": [{"name": "node", "from": "20.15.1", "to": "22.11.0"}]},
    ]})
push("dependency-updates", {"service": svc_of("clienti-api"), "engine": "renovate", "updates": [
    {"ref": "renovate/spring-boot-3.x", "title": "Aggiorna spring-boot alla 3.2.9", "update_type": "patch", "opened_at": at(3, 3),
     "packages": [{"name": "spring-boot", "from": "3.2.5", "to": "3.2.9"}]}]})

cookie_cve = "CVE-2026-44120"
def cookie(svc):
    # Il report completo del servizio (le vulnerabilità di prima più quella su cookie): un report sostituisce il precedente.
    v = {"id": cookie_cve, "package": "cookie", "version": "0.6.0", "purl": "pkg:npm/cookie@0.6.0", "fixed_in": "0.7.0", "severity": "high",
         "layer": "app", "url": f"https://vulnerabilita.example.test/{cookie_cve}"}
    return (vulns(svc, services[svc][2], new_today.get(svc, ())) if svc in services else []) + [v]
scan = (now - dt.timedelta(minutes=2)).isoformat().replace("+00:00", "Z")
prod = {svc: h[-1][1] for svc, h in history.items()}

# La libreria interna componenti-ui: servizio a sé, usato da area-clienti-web (la sua SBOM la elenca).
upstream_lib = ("WEB-AR", "digitale/componenti-ui", [("react", "18.3.1", "npm"), ("cookie", "0.6.0", "npm")])
lib = {"name": "componenti-ui", "repository": upstream_lib[1], "provider": "github", "url": "https://git.example.test/" + upstream_lib[1], "application": "WEB-AR"}
push("sboms", {"service": lib, "version": "1.4.0", "document": {"bomFormat": "CycloneDX", "specVersion": "1.5", "components": [
    {"type": "library", "name": n, "version": v, "purl": purl(n, v, e)} for n, v, e in upstream_lib[2]]}})
push("releases", {"service": lib, "version": "1.4.0", "environment": "prod", "at": at(20, 10), "change_number": "CHG0041021"})
push("vuln-reports", {"service": lib, "version": "1.4.0", "scanner": "grype", "scanned_at": scan, "vulnerabilities": cookie("componenti-ui")})
count += 1
web_comps = services["area-clienti-web"][2] + [("componenti-ui", "1.4.0", "npm")]
push("sboms", {"service": svc_of("area-clienti-web"), "version": prod["area-clienti-web"], "document": {"bomFormat": "CycloneDX", "specVersion": "1.5",
    "components": [{"type": "application" if e == "generic" else "library", "name": n, "version": v, "purl": purl(n, v, e)} for n, v, e in web_comps]}})
for svc in ("area-clienti-web", "pagamenti-gateway", "app-mobile-bff", "cruscotti-web"):
    push("vuln-reports", {"service": svc_of(svc), "version": prod[svc], "scanner": "trivy", "scanned_at": scan, "vulnerabilities": cookie(svc)})

# Stati diversi: componenti-ui corregge direttamente (in corso), il gateway forza cookie con un
# override (strada peggiore della ricetta), il BFF mobile ha già rilasciato la versione corretta,
# i cruscotti dichiarano «non ci riguarda»; area-clienti-web aspetta la nuova componenti-ui.
fixes.append(push("fix-attempts", {"service": lib, "ref": "fix/cookie", "base_version": "1.4.0", "version": "1.4.1", "status": "proposed", "engine": "correttore CI",
    "at": at(0, 6), "url": "https://git.example.test/digitale/componenti-ui/pull/77", "branch": "fix/cookie",
    "summary": "Aggiornata cookie alla 0.7.0.", "changes": [{"package": "cookie", "from": "0.6.0", "to": "0.7.0", "strategy": "direct"}],
    "checks": [{"name": "test", "before": "passed", "after": "passed"}], "tests": {"before": 140, "after": 140}, "fixed": [cookie_cve]}))
fixes.append(fix("pagamenti-gateway", "fix/cve-2026-44120", base_version="2.5.1", version="2.6.0-rc.3", status="ready", at=at(0, 6),
    summary="Forzata cookie alla 0.7.0 sotto express.", changes=[{"package": "cookie", "from": "0.6.0", "to": "0.7.0", "strategy": "override", "parent": "express"}],
    checks=[{"name": "test", "before": "passed", "after": "passed"}], tests={"before": 230, "after": 230}, fixed=[cookie_cve], overrides=["cookie"]))
fixes.append(fix("app-mobile-bff", "fix/cve-2026-44120", base_version="0.19.0", version="0.19.1", status="released", at=at(1, 9),
    summary="Aggiornata fastify, che porta cookie 0.7.0.", changes=[{"package": "cookie", "from": "0.6.0", "to": "0.7.0", "strategy": "parent", "parent": "fastify"}],
    checks=[{"name": "test", "before": "passed", "after": "passed"}], tests={"before": 88, "after": 88}, fixed=[cookie_cve]))
push("releases", {"service": svc_of("app-mobile-bff"), "version": "0.19.1", "environment": "prod", "at": at(0, 5), "change_number": "CHG0041051"})
push("vuln-reports", {"service": svc_of("app-mobile-bff"), "version": "0.19.1", "scanner": "trivy", "scanned_at": scan,
    "vulnerabilities": vulns("app-mobile-bff", services["app-mobile-bff"][2])})
count += 1
bi = next((i["application_key"] for i in call("GET", V + "/items?stage=all&q=" + cookie_cve)["items"] if i.get("service") == "cruscotti-web"), None)
call("POST", V + "/statements", {"cve": cookie_cve, "package": "cookie", "application": bi, "status": "not_affected",
    "justification": "vulnerable_code_not_in_execute_path", "note": "I cruscotti non leggono cookie dalle richieste: la funzione vulnerabile non viene mai chiamata.",
    "until": (dt.date.today() + dt.timedelta(days=90)).isoformat()}, ok=(201, 422))

def campaign(cve, body, close_note=""):
    if call("GET", V + "/campaigns?status=all&cve=" + cve)["items"]:
        return 0
    c = call("POST", V + "/campaigns", dict(body, cve=cve))
    if close_note:
        call("POST", V + "/campaigns/" + c["id"] + "/close", {"note": close_note})
    return 1
campaigns = campaign("CVE-2026-40311", {"title": "requests nei worker Python", "package": "requests",
    "recipe": {"package": "requests", "safe_version": "2.32.0", "strategy": "parent", "parent": "celery", "notes": "Aggiornare celery, che porta requests corretta."}},
    close_note="La correzione del worker è unita: il rilascio segue con il prossimo treno, lo segue il team.")
campaigns += campaign(cookie_cve, {"title": "cookie nei servizi web", "package": "cookie", "upstream_service": "componenti-ui", "upstream_version": "1.4.1",
    "recipe": {"package": "cookie", "safe_version": "0.7.0", "strategy": "parent", "parent": "express",
               "notes": "Aggiornare la libreria che porta cookie (express, fastify). Niente override: se la libreria non è pronta, si apre un'eccezione."}})
# --- fine BLOCCO passo 5 -----------------------------------------------------------------------
print(f"DevSecOps: {len(services)} servizi, {count} rilasci in produzione, 2 servizi non ancora sulla pipeline, {len(fixes)} correzioni giudicate, {op_count} operazioni, {campaigns} campagne.")
PY
