"""Rilasci, vulnerabilità ed eccezioni sulle applicazioni esistenti (le stesse chiamate che farebbe una pipeline)."""
from core import day, quote, stamp
from ctx import say, section
from people import app_code, app_key

FORMAT = "regia.devsecops/v1"

CHECKS = [
    {"name": "unit-tests", "mode": "block", "outcome": "passed", "summary": "412 test passati"},
    {"name": "sast", "mode": "block", "outcome": "passed", "summary": "Nessun difetto bloccante"},
    {"name": "sbom", "mode": "warn", "outcome": "passed", "summary": "Elenco dei componenti generato"},
]

# ruolo app, nome del servizio, versione, ambiente, giorni fa, change (chiave locale) o None, stato, CVE al rilascio
RELEASES = [
    ("portal", "portale-clienti", "2.3.0", "production", -40, None, "published", dict(critical=0, high=1, medium=5, low=9)),
    ("portal", "portale-clienti", "2.4.0", "staging", -6, "portal_24", "published", dict(critical=0, high=2, medium=5, low=9)),
    ("portal", "portale-clienti", "2.4.0", "production", -1, "portal_24", "published", dict(critical=0, high=2, medium=5, low=9)),
    ("claims", "gestione-sinistri", "5.8.2", "production", -12, None, "published", dict(critical=1, high=3, medium=6, low=11)),
    ("pricing", "tariffazione-auto", "3.1.1", "production", -3, "premium_fix", "published", dict(critical=0, high=0, medium=2, low=4)),
    ("payments", "pagamenti-incassi", "7.0.0-rc1", None, -2, "gateway", "candidate", dict(critical=0, high=1, medium=3, low=2)),
]

# servizio, versione, vulnerabilità: (id, pacchetto, versione, corretta in, gravità, livello, sintesi)
FINDINGS = {
    ("portale-clienti", "2.4.0", "portal"): [
        ("CVE-2023-44487", "golang.org/x/net", "0.15.0", "0.17.0", "high", "app", "HTTP/2 rapid reset"),
        ("CVE-2021-23337", "lodash", "4.17.20", "4.17.21", "high", "app", "Command injection in template"),
        ("CVE-2023-26136", "tough-cookie", "4.0.0", "4.1.3", "medium", "app", "Prototype pollution"),
        ("CVE-2023-45857", "axios", "1.5.1", "1.6.0", "medium", "app", "Esposizione del token XSRF"),
    ],
    ("gestione-sinistri", "5.8.2", "claims"): [
        ("CVE-2022-22965", "org.springframework:spring-beans", "5.3.17", "5.3.18", "critical", "app", "Spring4Shell"),
        ("CVE-2022-1471", "org.yaml:snakeyaml", "1.30", "2.0", "high", "app", "Deserializzazione non sicura"),
        ("CVE-2022-31692", "org.springframework.security:spring-security-core", "5.7.3", "5.7.5", "high", "app", "Bypass dell'autorizzazione"),
        ("CVE-2023-34055", "org.springframework.boot:spring-boot", "2.7.12", "2.7.18", "medium", "app", "Denial of service"),
    ],
    ("pagamenti-incassi", "7.0.0-rc1", "payments"): [
        ("CVE-2023-38545", "curl", "7.88.1", "8.4.0", "high", "image", "SOCKS5 heap overflow"),
        ("CVE-2023-0286", "openssl", "3.0.7", "3.0.8", "high", "image", "Confusione di tipo X.400"),
    ],
}

EXCEPTIONS = [  # ruolo app, gravità dei finding da coprire, motivazione, compensazione, giorni di validità, approvata
    ("portal", "medium", "La libreria interessata non è raggiungibile dall'esterno: viene usata solo nel rendering lato server dei documenti interni.",
     "Rete isolata, nessun cookie di terze parti accettato, correzione prevista nel rilascio 2.5.", 60, True),
    ("claims", "medium", "L'aggiornamento di spring-boot richiede la migrazione del database in programma: la correzione segue quel cambiamento.",
     "Limite di richieste sul servizio esposto e monitoraggio dei picchi di carico.", 45, False),
]


def run_releases(ctx):
    section("Rilasci")
    api = ctx.api
    for role, service, version, env, ago, change, state, cves in RELEASES:
        code = app_code(ctx, role)
        if not code:
            continue
        listed = ctx.items(f"/devsecops/releases?q={quote(version)}&application={quote(code)}")
        if any(r.get("version") == version and (r.get("service") or "").lower() == service and (r.get("environment") or "") == (env or "") for r in listed):
            say(f"  esiste {service} {version} {env or ''}")
            continue
        body = {"format": FORMAT, "service": {"name": service, "application": code}, "version": version, "at": stamp(ago, 9),
                "checks": CHECKS, "cves_at_release": cves, "state": state, "requested_by": "release@assicurazioni-prova.test"}
        if env:
            body["environment"] = env
        chg = ctx.changes.get(change) if change else None
        if chg and chg.get("key"):
            body["change_number"] = chg["key"]
        if env == "production" and chg:
            body["approved_by"] = "CAB Assicurazioni Prova"
            body["approved_at"] = stamp(ago - 1, 15)
        api.call("POST", "/devsecops/releases", body, soft=True)
        say(f"  {service} {version} {env or 'candidata'}")


def run_vulnerabilities(ctx):
    section("Vulnerabilità")
    api = ctx.api
    for (service, version, role), items in FINDINGS.items():
        code = app_code(ctx, role)
        if not code:
            continue
        report = {"format": FORMAT, "service": {"name": service, "application": code}, "version": version,
                  "scanner": "grype", "scanned_at": stamp(-1, 6), "environment": "production" if role != "payments" else "staging",
                  "vulnerabilities": [{"id": cve, "package": pkg, "version": ver, "fixed_in": fix, "severity": sev, "layer": layer, "summary": summ}
                                      for cve, pkg, ver, fix, sev, layer, summ in items]}
        api.call("POST", "/devsecops/vuln-reports", report, soft=True)
        say(f"  analisi di {service} {version}: {len(items)} vulnerabilità")
    manual = [("portal", "PT-2026-ASP-01", "high", "Enumerazione delle pratiche tramite identificativo sequenziale",
               "Il test di penetrazione ha mostrato che l'identificativo della pratica è prevedibile e l'accesso non viene ricontrollato sul proprietario."),
              ("claims", "PT-2026-ASP-02", "medium", "Messaggi d'errore con dettagli interni",
               "Alcuni errori restituiscono il percorso dei file e la versione del framework.")]
    for role, ref, severity, title, text in manual:
        code = app_code(ctx, role)
        if code:
            api.call("POST", "/devsecops/vuln/manual", {
                "application": code, "kind": "pentest", "title": title, "severity": severity, "reference": ref,
                "description": text, "reporter": "Studio di sicurezza indipendente (fittizio)", "found_at": day(-25)}, soft=True)


def run_exceptions(ctx):
    section("Eccezioni alle vulnerabilità")
    api = ctx.api
    existing = ctx.items("/devsecops/vuln/exceptions")
    for role, severity, reason, compensating, days, approve in EXCEPTIONS:
        key = app_key(ctx, role)
        if not key:
            continue
        if any((e.get("application_key") == key and e.get("reason") == reason) for e in existing):
            say(f"  esiste l'eccezione su {key}")
            continue
        items = ctx.items(f"/devsecops/vuln/items?application={quote(key)}&severity={severity}&limit=5")
        ids = [i["id"] for i in items if i.get("id")][:2]
        if not ids and not api.offline:
            api.note(f"nessun finding {severity} su {key}: eccezione saltata")
            continue
        body = {"ids": ids, "reason": reason, "compensating": compensating, "until": day(days), "kind": "eccezione"}
        made, err = api.attempt("POST", "/devsecops/vuln/exceptions", body)
        if err is not None and "no_policy" in err.code:
            api.call("PUT", "/devsecops/vuln/config/exception-policy", {
                "rules": [{"when": {}, "steps": [{"approvers": [{"member": ctx.person("ciso")}]}]}]}, soft=True)
            made = api.call("POST", "/devsecops/vuln/exceptions", body, soft=True)
        elif err is not None:
            api.note(f"{err} (eccezione su {key})")
            continue
        say(f"  eccezione su {key}" + (" (approvata)" if approve else " (in attesa)"))
        if approve and made:
            ctx.decide(key, comment="Rischio accettato con le misure compensative indicate.")
