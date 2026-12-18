#!/usr/bin/env bash
# Le novità di fine novembre 2026 nel tenant "demo" (solo sviluppo e prova), per provarle e
# fotografarle: commit legati agli elementi (pagina del rilascio, «In produzione dal…»),
# certificazione del rilascio con evidenza, ServiceNow e ALM letti dai finti di `regia dev`,
# automazioni, questionari precompilati e conversazione con l'AI finta, revisione degli accessi
# con scadenze e applicazioni, gruppi dell'IdP mappati. Ogni parte va avanti anche se un'altra
# non riesce (ATTENZIONE: …) ed è il più possibile idempotente.
#
# Uso: scripts/dev-demo-news.sh [url]  — dopo gli altri script demo (lo richiama dev-demo-data.sh).
# ServiceNow e ALM: servono il binario di Regia (M, come in dev-seed.sh; predefinito ./bin/regia-dev)
# e un Regia avviato con --dev (i finti ascoltano su 127.0.0.1). Senza, quella parte si salta.
# L'AI finta (fornitore «fake») esiste solo con --dev: altrimenti la parte dell'AI si salta.
set -euo pipefail
B=${1:-http://127.0.0.1:8080}
PW=${REGIA_DEV_PASSWORD:-'prova-locale-2026!'}
M=${M:-$(cd "$(dirname "$0")/.." && pwd)/bin/regia-dev}
python3 - "$B" "$PW" "$M" <<'PY'
import datetime as dt, hashlib, http.cookiejar, json, os, socket, subprocess, sys, time, traceback, urllib.error, urllib.parse, urllib.request

base, pw, regia_bin = sys.argv[1], sys.argv[2], sys.argv[3]


class Err(Exception):
    def __init__(self, method, path, code, body):
        super().__init__(f"{method} {path}: HTTP {code}: {body[:300]}")
        self.code = code


def session():
    jar = http.cookiejar.CookieJar()
    return urllib.request.build_opener(urllib.request.HTTPCookieProcessor(jar))


def call(web, method, path, body=None, token=None, ok=(200, 201, 202, 204)):
    data = None if body is None else json.dumps(body).encode()
    req = urllib.request.Request(base + path, data=data, method=method)
    if body is not None:
        req.add_header("Content-Type", "application/json")
    if token:
        req.add_header("Authorization", "Bearer " + token)
    try:
        with (web.open(req) if not token else urllib.request.urlopen(req)) as r:
            raw = r.read()
            if r.status not in ok:
                raise Err(method, path, r.status, raw.decode(errors="replace"))
            return json.loads(raw) if raw else {}
    except urllib.error.HTTPError as e:
        raise Err(method, path, e.code, e.read().decode(errors="replace"))


def login(email):
    web = session()
    me = call(web, "POST", "/api/v1/auth/login", {"email": email, "password": pw})
    demo = next(t["tenant_id"] for t in me["tenants"] if t["slug"] == "demo")
    call(web, "POST", "/api/v1/me/tenant", {"tenant_id": demo})
    me = call(web, "GET", "/api/v1/me")
    return web, me


web, me = login("admin@demo.test")
api = lambda method, path, body=None, ok=(200, 201, 202, 204): call(web, method, path, body, ok=ok)

now = dt.datetime.now(dt.timezone.utc).replace(microsecond=0)


def at(days, hour=10, minute=0):
    return (now - dt.timedelta(days=days)).replace(hour=hour, minute=minute, second=0).isoformat().replace("+00:00", "Z")


def find(query, title=None):
    items = api("GET", "/api/v1/elements?limit=50&q=" + urllib.parse.quote(query))["items"]
    if title:
        items = [i for i in items if i["title"] == title]
    return items[0] if items else None


def key_of(title, query=""):
    el = find(f'{query} "{title}"'.strip(), title)
    if el is None:
        raise RuntimeError(f"elemento non trovato: {title}")
    return el["key"]


done, skipped = [], []


def part(name):
    def wrap(fn):
        try:
            fn()
            done.append(name)
        except Exception as e:  # una parte che non riesce non ferma le altre
            print(f"ATTENZIONE: {name}: {e}", file=sys.stderr)
            if os.environ.get("DEMO_DEBUG"):
                traceback.print_exc()
            skipped.append(name)
        return fn
    return wrap


tok = api("POST", "/api/v1/me/tokens", {"name": "Pipeline demo (novità)", "expires_in_days": 30, "scopes": ["devsecops.write"]})["token"]


def push(kind, payload):
    return call(None, "POST", "/api/v1/devsecops/" + kind, dict(payload, format="regia.devsecops/v1"), token=tok).get("result", {})


# ---------------------------------------------------------------------------
# 1. Commit legati agli elementi (API di push), prima dei rilasci di produzione della demo:
# area-clienti-web 41/27/12 giorni fa, clienti-api 38/20/6 (scripts/dev-demo-devsecops.sh).
def b2b_window(service, b2b):
    """Finestra (da, a] dell'ultimo rilascio di produzione del portale B2B sul servizio: i commit
    che ci cadono dentro sono gli elementi di quel rilascio (dev-demo-dora.sh aggiunge rilasci
    quasi giornalieri, quindi la finestra è corta e va letta, non indovinata)."""
    rels = [r for r in api("GET", "/api/v1/devsecops/overview")["releases"]
            if r["service"] == service and r.get("production") and r.get("change_number") == b2b]
    if not rels:
        return None
    w = api("GET", f"/api/v1/devsecops/releases/{max(rels, key=lambda r: r['at'])['id']}")["window"]
    parse = lambda s: dt.datetime.fromisoformat(s.replace("Z", "+00:00")) if s else None
    return parse(w.get("from")), parse(w["to"])


def inside(win, i, n, fallback_days):
    """L'i-esimo di n istanti distribuiti nella finestra (o, senza finestra, giorni fa)."""
    if not win:
        return at(fallback_days, 9 + i)
    start, end = win
    start = start or end - dt.timedelta(days=1)
    t = start + (end - start) * (i + 1) / (n + 1)
    return t.replace(microsecond=0).isoformat().replace("+00:00", "Z")


@part("commit legati agli elementi")
def _commits():
    k = lambda t: key_of(t)
    b2b = key_of("Portale clienti B2B, seconda fase", "tipo: business_request")
    spid, contratti, fatture, ticket = k("Accesso con SPID e CIE"), k("Elenco dei contratti con filtri"), k("Scarico delle fatture in PDF"), k("Pagina dei ticket di assistenza")
    safari, fuso = k("Il logout non chiude la sessione su Safari"), k("Date dei contratti nel fuso sbagliato")
    cursore, firmato, timeout = k("API contratti: paginazione a cursore"), k("API fatture: download firmato"), k("Timeout sulle anagrafiche con più di 500 contratti")
    web_win, api_win = b2b_window("area-clienti-web", b2b), b2b_window("clienti-api", b2b)
    # (istante, messaggio, autore, pull request): un gruppo nella finestra dell'ultimo rilascio del
    # portale, qualcosa prima (già in produzione da tempo) e dopo (il lavoro continua).
    web_batch = [f"{contratti} elenco dei contratti con filtri per stato e scadenza",
                 f"Merge pull request #212 da feature/{fatture}-pdf\n\n{fatture} primo scarico delle fatture in PDF",
                 f"fixes {safari} chiude la sessione anche su Safari",
                 f"{fuso} date dei contratti nel fuso del cliente"]
    api_batch = [f"{cursore} cursore anche sulle fatture",
                 f"{firmato} download delle fatture con URL firmato",
                 f"fixes {timeout} indice sulle anagrafiche con molti contratti"]
    authors = ["Marco Ferri", "Sara Riva", "Elena Sala", "Paolo Conti"]
    plan = {
        ("area-clienti-web", "digitale/area-clienti-web"):
            [(at(30, 15), f"{spid} accesso con SPID e CIE\n\nPulsanti dei due provider e ritorno alla pagina di partenza.", "Giulia Neri"),
             (at(29, 11), f"{spid} logout anche dalla sessione SPID", "Giulia Neri")]
            + [(inside(web_win, i, len(web_batch), 13), m, authors[i % 4]) for i, m in enumerate(web_batch)]
            + [(at(1, 11), f"{fatture} nome del file con il numero della fattura", "Marco Ferri"),
               (at(0, 9), f"{ticket} pagina dei ticket: elenco e dettaglio", "Luca Moretti")],
        ("clienti-api", "digitale/clienti-api"):
            [(at(24, 15), f"{cursore} paginazione a cursore sull'elenco dei contratti", "Paolo Conti")]
            + [(inside(api_win, i, len(api_batch), 7), m, authors[(i + 2) % 4]) for i, m in enumerate(api_batch)],
    }
    total = 0
    for (svc, repo), commits in plan.items():
        body = []
        for when, msg, author in commits:
            sha = hashlib.sha1((repo + msg).encode()).hexdigest()
            c = {"sha": sha, "message": msg, "author": author, "at": when, "url": f"https://git.example.test/{repo}/commit/{sha}"}
            if msg.startswith("Merge pull request #"):
                c.update(source="pull_request", pr_number=212)
            body.append(c)
        r = push("commits", {"service": {"name": svc, "repository": repo}, "commits": body})
        total += len(body)
        print(f"  {svc}: {r.get('summary', '')}")
    print(f"Commit legati agli elementi: {total} inviati.")


# ---------------------------------------------------------------------------
# Controlli GRC per le evidenze automatiche della certificazione e dei test.
def ensure_evidence_map(sources):
    # Si aggiunge alla mappa che c'è (dev-demo-gate.sh mappa controlli e gate): PUT la sostituisce.
    cur = (api("GET", "/api/v1/devsecops/gate/config").get("evidence") or {}).get("items") or []
    items = [{k: i[k] for k in ("source", "control", "valid_days", "production_only") if i.get(k) is not None} for i in cur]
    have = {i["source"] for i in items}
    controls = api("GET", "/api/v1/elements?limit=50&q=" + urllib.parse.quote("tipo: control"))["items"]
    if not controls:
        raise RuntimeError("nessun controllo nel tenant demo")
    pick = next((c for c in controls if "modific" in c["title"].lower() or "rilasc" in c["title"].lower() or "change" in c["title"].lower()), controls[0])
    for s in sources:
        if s not in have:
            items.append({"source": s, "control": pick["key"]})
    api("PUT", "/api/v1/devsecops/gate/evidence-map", {"items": items})
    return pick["key"]


def certify(number):
    view = api("GET", f"/api/v1/devsecops/changes/{urllib.parse.quote(number)}/certification")
    if view.get("generated"):
        return view, False
    return api("POST", f"/api/v1/devsecops/changes/{urllib.parse.quote(number)}/certification", {}), True


# ---------------------------------------------------------------------------
# 2. Certificazione del rilascio del portale B2B: richiesta, elementi (dai commit), test della pipeline.
@part("certificazione del portale B2B")
def _cert_b2b():
    ctl = ensure_evidence_map(["certification", "tests"])
    b2b = key_of("Portale clienti B2B, seconda fase", "tipo: business_request")
    _, made = certify(b2b)
    print(f"Certificazione del change {b2b}: {'generata' if made else 'già presente'} (evidenza sul controllo {ctl}).")


# ---------------------------------------------------------------------------
# 3. ServiceNow e ALM dai finti di `regia dev`, allineati ai numeri di change della demo.
def free_port():
    s = socket.socket()
    s.bind(("127.0.0.1", 0))
    p = s.getsockname()[1]
    s.close()
    return p


def start_fake(cmd, port, path=""):
    p = subprocess.Popen([regia_bin, "dev", cmd, "--regia-demo", "--addr", f"127.0.0.1:{port}"], stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    for _ in range(50):
        try:
            with socket.create_connection(("127.0.0.1", port), timeout=0.2):
                return p
        except OSError:
            time.sleep(0.1)
    p.terminate()
    raise RuntimeError(f"il finto {cmd} non è partito")


def wait_run(prefix, iid):
    for _ in range(120):
        runs = api("GET", f"{prefix}/integrations/{iid}/runs").get("items") or []
        if runs and runs[0].get("status") not in ("running", "queued", None):
            return runs[0]
        time.sleep(0.5)
    raise RuntimeError("la sincronizzazione non è finita entro un minuto")


def upsert_integration(prefix, name, body):
    for it in api("GET", f"{prefix}/integrations").get("items") or []:
        if it.get("name") == name:
            api("PATCH", f"{prefix}/integrations/{it['id']}", dict(body, name=name, active=True))
            return it["id"]
    return api("POST", f"{prefix}/integrations", dict(body, name=name))["id"]


def pause(prefix, iid, body, name):
    # Spenta dopo la lettura: il finto non c'è più e la sincronizzazione periodica darebbe errori.
    api("PATCH", f"{prefix}/integrations/{iid}", dict(body, name=name, active=False))


apps = {a["code"]: a for a in api("GET", "/api/v1/architecture/applications?limit=200")["items"]}

if not (os.path.isfile(regia_bin) and os.access(regia_bin, os.X_OK)):
    print(f"ServiceNow e ALM: binario {regia_bin} non trovato, salto (indica M=…/regia).")
else:
    @part("ServiceNow (finto)")
    def _servicenow():
        port = free_port()
        fake = start_fake("fake-servicenow", port)
        try:
            prefix, name = "/api/v1/devsecops/servicenow", "ServiceNow demo"
            body = {"base_url": f"http://127.0.0.1:{port}", "auth": "basic", "username": "regia.lettura", "password": "finta-password-sviluppo",
                    "code_field": "u_codice", "priorities": [1, 2], "private_network": True}
            iid = upsert_integration(prefix, name, body)
            api("POST", f"{prefix}/integrations/{iid}/discover")
            sugg = [s["id"] for s in api("GET", f"{prefix}/integrations/{iid}/services")["items"] if s.get("status") == "suggested"]
            if sugg:
                api("POST", f"{prefix}/integrations/{iid}/services/accept", {"ids": sugg})
            api("POST", f"{prefix}/integrations/{iid}/sync")
            run = wait_run(prefix, iid)
            pause(prefix, iid, body, name)
            print(f"ServiceNow: lettura {run.get('status')}, {json.dumps(run.get('stats', {}), ensure_ascii=False)}")
        finally:
            fake.terminate()

    @part("ALM/Quality Center (finto)")
    def _alm():
        port = free_port()
        fake = start_fake("fake-alm", port)
        try:
            prefix, name = "/api/v1/devsecops/alm", "ALM demo"
            body = {"base_url": f"http://127.0.0.1:{port}/qcbin", "auth": "apikey", "client_id": "regia-finto", "client_secret": "finto-segreto-sviluppo",
                    "private_network": True, "projects": [{"domain": "QUALITA", "project": "Pagamenti"}, {"domain": "QUALITA", "project": "App_mobile"}]}
            iid = upsert_integration(prefix, name, body)
            api("POST", f"{prefix}/integrations/{iid}/sync")
            run = wait_run(prefix, iid)
            want = {"Pagamenti": "PAY", "App_mobile": "APP-MOB"}
            for u in api("GET", f"{prefix}/integrations/{iid}/units")["items"]:
                code = want.get(u.get("name"))
                if code and code in apps and u.get("status") != "confirmed":
                    api("PUT", f"{prefix}/integrations/{iid}/units/{u['id']}", {"status": "confirmed", "application_id": apps[code]["id"]})
            pause(prefix, iid, body, name)
            print(f"ALM: lettura {run.get('status')}, {json.dumps(run.get('stats', {}), ensure_ascii=False)}")
        finally:
            fake.terminate()

    @part("certificazione dei pagamenti")
    def _cert_pay():
        if "ServiceNow (finto)" not in done or "ALM/Quality Center (finto)" not in done:
            raise RuntimeError("senza i dati di ServiceNow e ALM la certificazione resterebbe incompleta: non la genero")
        _, made = certify("CHG0041044")
        print(f"Certificazione del change CHG0041044 (ServiceNow e ALM): {'generata' if made else 'già presente'}.")


# ---------------------------------------------------------------------------
# 4. Automazioni: regole su cambio di campo e a tempo nella richiesta e nel controllo.
def add_rules(process, rules):
    cur = api("GET", f"/api/v1/processes/{process}")["current"]
    have = {r.get("key") for r in cur.get("rules") or []}
    new = [r for r in rules if r["key"] not in have]
    if not new:
        return []
    cur["rules"] = (cur.get("rules") or []) + new
    probs = api("POST", f"/api/v1/processes/{process}/check", {"definition": cur}).get("problems") or []
    errors = [p for p in probs if p.get("severity", "error") == "error"]
    if errors:
        raise RuntimeError(f"{process}: {json.dumps(errors, ensure_ascii=False)[:400]}")
    api("PUT", f"/api/v1/processes/{process}/draft", {"definition": cur, "notes": "Automazioni della demo"})
    # Transizione automatica: gli elementi già avviati passano alla versione nuova nella stessa
    # fase, così le regole nuove valgono anche per loro (senza, restano sulla versione vecchia).
    api("POST", f"/api/v1/processes/{process}/publish", {"notes": "Automazioni della demo", "transition": {"default": "auto"}})
    return [r["key"] for r in new]


def act(kind, role="", **params):
    a = {"kind": kind, "params": params}
    if role:
        a["role"] = role  # destinatario della notifica: chi ha il ruolo sull'elemento
    return a


@part("automazioni")
def _automations():
    added = add_rules("demand_standard", [
        {"key": "demo_urgenza_alta", "name": "Urgenza alzata", "on": "change:urgenza", "when": "urgenza: Alta", "actions": [
            act("notify", role="demand_manager", message="{{chiave}} «{{titolo}}» è passata a urgenza alta (prima: {{prima.urgenza}})."),
            act("add_comment", text="Urgenza alzata da {{prima.urgenza}} ad Alta: da riesaminare nel prossimo triage."),
        ]},
        {"key": "demo_golive_vicino", "name": "Go-live fra 30 giorni", "on": "at:data_desiderata:-30", "actions": [
            act("notify", followers="true", message="Mancano 30 giorni al go-live di {{chiave}} «{{titolo}}»."),
            act("add_comment", text="Go-live desiderato il {{data_desiderata}}: controllare piano di rilascio e comunicazioni."),
        ]},
        # Il giro settimanale cade nel giorno di oggi: la prima esecuzione si vede entro un quarto
        # d'ora (il lavoratore delle automazioni gira ogni 15 minuti).
        {"key": "demo_giro_settimanale", "name": "Giro settimanale della valutazione", "on": f"every:week:{now.isoweekday()}", "when": "fase: Valutazione", "actions": [
            act("add_comment", text="Ancora in valutazione il {{data}}: serve una decisione nel prossimo comitato."),
        ]},
    ])
    added += add_rules("control_standard", [
        {"key": "demo_evidenze_scadenza", "name": "Evidenze in scadenza", "on": "at:evidenze.prossima_scadenza:-30", "actions": [
            act("create_linked", type="task", title="Rinnovare le evidenze di {{chiave}} «{{titolo}}»", relation="concerns", space="INT"),
            act("notify", role="control_owner", message="Le evidenze di {{chiave}} scadono fra 30 giorni: c'è un'attività per rinnovarle."),
        ]},
    ])
    api("PUT", "/api/v1/automation/settings", {"enabled": True, "run_hour": 0, "max_per_run": 200})
    # Il cambio di urgenza fa scattare subito la regola (notifica e commento): una volta sola,
    # quando la regola nasce.
    el, alta = None, None
    if "demo_urgenza_alta" in added:
        for it in api("GET", "/api/v1/elements?limit=20&q=" + urllib.parse.quote("tipo: business_request fase: aperta"))["items"]:
            full = api("GET", f"/api/v1/elements/{it['key']}")
            # In approvazione la richiesta è in sola lettura: si sceglie un'altra.
            if any(r.get("status") == "pending" for r in full.get("approvals") or []):
                continue
            f = next((c for c in full.get("custom_fields") or [] if c.get("key") == "urgenza"), None)
            if not f:
                continue
            names = {o["id"]: o["name"] for o in f.get("options") or []}
            alta = next((oid for oid, name in names.items() if name == "Alta"), None)
            if f.get("value") and names.get(f["value"]) != "Alta" and alta:
                el = full["element"]
                break
    if el:
        api("PATCH", f"/api/v1/elements/{el['id']}", {"version": el["version"], "fields": {"urgenza": alta}})
        print(f"Automazioni: {len(added)} regole nuove; {el['key']} portata a urgenza alta (la regola è scattata).")
    else:
        print(f"Automazioni: {len(added)} regole nuove.")


# ---------------------------------------------------------------------------
# 5. AI finta: questionari precompilati e una conversazione con l'assistente.
@part("AI: questionari e assistente")
def _ai():
    st = api("GET", "/api/v1/ai/settings")
    s = st.get("settings") or st
    if not s.get("enabled"):
        try:
            pid = api("POST", "/api/v1/ai/providers", {"kind": "fake", "name": "Finto (demo)"})["id"]
        except Err as e:
            print(f"AI: fornitore finto non disponibile (serve --dev), salto: {e}")
            return
        api("PUT", "/api/v1/ai/settings", {"enabled": True, "mask_personal_data": True,
                                           "deep": {"provider_id": pid, "model": "finto-approfondito"}, "fast": {"provider_id": pid, "model": "finto-rapido"}})
    # La security review dell'area riservata impara da quella conclusa delle API clienti, se le
    # due applicazioni sono «simili» (stessa classificazione dei dati e criticità): l'area
    # riservata del portale B2B tratta gli stessi dati dei clienti, quindi critica come le API.
    web_ar = apps.get("WEB-AR")
    if web_ar and web_ar.get("criticality") != (apps.get("API-CLI") or {}).get("criticality"):
        api("PATCH", f"/api/v1/architecture/applications/{web_ar['id']}", {"criticality": apps["API-CLI"]["criticality"]})
    rv = find('tipo: review "Security review" "Frontend area riservata"')
    if rv:
        # Le proposte le chiede chi compila: il responsabile della compilazione (Paolo Riva, lead@).
        dweb, _ = login("lead@demo.test")
        view = call(dweb, "GET", f"/api/v1/reviews/{rv['key']}")
        if not any(p.get("confidence") not in (None, "nessuna") for p in view.get("ai_proposals") or []):
            for sec in [x["key"] for x in (view.get("template") or {}).get("sections") or []]:
                try:
                    call(dweb, "POST", f"/api/v1/reviews/{rv['key']}/ai-proposals", {"section": sec})
                except Err as e:
                    if e.code != 422:  # 422: sezione senza domande da proporre
                        raise
        n = len(call(dweb, "GET", f"/api/v1/reviews/{rv['key']}").get("ai_proposals") or [])
        print(f"Questionari: {n} proposte dell'AI su {rv['key']} (dalla valutazione conclusa delle API clienti).")
    if not (api("GET", "/api/v1/ai/conversations").get("items") or []):
        conv = None
        for q in ("quali richieste sono in valutazione?", "cerca portale clienti", "a che punto è il portale clienti B2B?"):
            body = {"question": q}
            if conv:
                body["conversation_id"] = conv
            conv = api("POST", "/api/v1/ai/ask", body)["conversation"]["id"]
        print("Assistente: una conversazione con tre domande.")


# ---------------------------------------------------------------------------
# 6. Revisione degli accessi: scadenze, una campagna su Regia, un'applicazione con i conti.
@part("revisione degli accessi")
def _access():
    members = api("GET", "/api/v1/admin/members?limit=200")
    members = members.get("items") or members.get("members") or []
    by_email = {m.get("email"): m for m in members}
    soon = (now + dt.timedelta(days=45)).date().isoformat()
    for email in ("dev2@demo.test", "revisore@demo.test"):
        m = by_email.get(email)
        if m and not m.get("access_until"):
            api("PUT", f"/api/v1/admin/members/{m['id']}/expiry", {"access_until": soon})
    dm = by_email.get("dm@demo.test")
    campaigns = api("GET", "/api/v1/access-reviews").get("items") or []
    titles = {c.get("title"): c for c in campaigns}
    title = "Revisione semestrale degli accessi"
    if title not in titles and dm:
        c = api("POST", "/api/v1/access-reviews", {"kind": "regia", "title": title, "due_on": (now + dt.timedelta(days=14)).date().isoformat(),
                                                   "default_reviewer_id": dm["id"]})
        ref = str(c["number"])
        api("POST", f"/api/v1/access-reviews/{ref}/launch")
        dweb, _ = login("dm@demo.test")
        items = call(dweb, "GET", f"/api/v1/access-reviews/{ref}/items").get("items") or []
        keep = [i["id"] for i in items[:6]]
        if keep:
            call(dweb, "POST", f"/api/v1/access-reviews/{ref}/decide", {"ids": keep, "decision": "keep", "note": "confermato nel riesame semestrale"})
        if len(items) > 7:
            try:
                call(dweb, "POST", f"/api/v1/access-reviews/{ref}/decide", {"ids": [items[7]["id"]], "decision": "revoke", "note": "non lavora più su questi progetti"})
            except Err as e:
                print(f"  revoca di prova non applicata: {e}")
        print(f"Revisione degli accessi: campagna {ref} su Regia aperta, {len(keep)} decisioni prese.")
    pay = next((a for a in api("GET", "/api/v1/access/applications").get("items") or [] if a.get("code") == "PAY"), None)
    if pay:
        akey = pay["key"]
        accounts = [
            {"account": "amoretti", "email": "dev@demo.test", "name": "Anna Moretti", "roles": ["operatore", "amministratore"], "privileged": True, "last_login_at": at(2)},
            {"account": "mricci", "email": "dev2@demo.test", "name": "Marco Ricci", "roles": ["operatore"], "last_login_at": at(9)},
            {"account": "gbassi", "email": "finanza@demo.test", "name": "Giulia Bassi", "roles": ["riconciliazione"], "last_login_at": at(1)},
            {"account": "fbassi", "email": "revisore@demo.test", "name": "Franco Bassi", "roles": ["lettura"], "last_login_at": at(40)},
            {"account": "fornitore.acme", "email": "assistenza@acme-pagamenti.test", "name": "Assistenza Acme", "roles": ["supporto"], "privileged": True, "last_login_at": at(120)},
        ]
        call(web, "POST", f"/api/v1/access/applications/{urllib.parse.quote(akey)}/accounts", {"accounts": accounts})
        atitle = "Accessi al modulo pagamenti"
        if atitle not in titles:
            c = api("POST", "/api/v1/access-reviews", {"kind": "applications", "title": atitle, "scope": {"applications": [akey]},
                                                       "due_on": (now + dt.timedelta(days=21)).date().isoformat(), "undecided": "revoke"})
            api("POST", f"/api/v1/access-reviews/{c['number']}/launch")
            print(f"Revisione degli accessi: campagna {c['number']} sull'applicazione {akey} con {len(accounts)} conti.")


# ---------------------------------------------------------------------------
# 7. Identità aziendale: gruppi dell'IdP mappati su gruppi di Regia (dati dimostrativi).
# Un gruppo di Regia mappato è governato dall'IdP: i suoi membri li decide solo l'IdP, e la
# mappatura toglie quelli messi a mano. Per questo la demo mappa gruppi propri, nuovi, e non
# tocca quelli che il resto della demo usa per ruoli e regole (Demand management, Architetture…).
@part("gruppi dell'IdP")
def _idp():
    idp = api("GET", "/api/v1/admin/idp")
    groups = {g.get("external_id"): g for g in idp.get("groups") or []}
    def regia_groups():
        r = api("GET", "/api/v1/admin/groups")
        return {g["name"]: g for g in (r.get("items") or r.get("groups") or [])}
    regia = regia_groups()
    targets = ["Fornitori del portale (dall'IdP)", "Utenti dell'area clienti (dall'IdP)"]
    for name in targets:
        if name not in regia:
            api("POST", "/api/v1/admin/groups", {"name": name})
    regia = regia_groups()
    wanted = [("grp-fornitori-portale", "Fornitori del portale", targets[0]),
              ("grp-utenti-area-clienti", "Utenti dell'area clienti", targets[1]),
              ("grp-fornitore-acme", "Fornitore Acme", None)]
    n = 0
    for ext, disp, target in wanted:
        g = groups.get(ext) or api("POST", "/api/v1/admin/idp/groups", {"external_id": ext, "display_name": disp})
        gid = g.get("id")
        mapped = {m.get("group_id") for m in g.get("mappings") or []}
        if target and target in regia and regia[target]["id"] not in mapped:
            api("POST", "/api/v1/admin/idp/mappings", {"idp_group_id": gid, "group_id": regia[target]["id"]})
            n += 1
    print(f"Identità aziendale: {len(wanted)} gruppi dell'IdP, {n} mappature nuove (su gruppi propri della demo).")


# ---------------------------------------------------------------------------
# 8. Continuità: solo un controllo (i dati li carica dev-demo-continuity.sh).
@part("continuità (controllo)")
def _continuity():
    bia = [i["bia"] for i in api("GET", "/api/v1/continuity/bia").get("items") or [] if i.get("bia")]
    tests = sum(len(r.get("tests") or []) for r in api("GET", "/api/v1/continuity/tests").get("rows") or [])
    approved = [b for b in bia if b.get("approved_version")]
    print(f"Continuità: {len(bia)} BIA ({len(approved)} approvate), {tests} test di resilienza nell'anno.")


print(f"Novità della demo: fatte {len(done)} parti" + (f", non riuscite: {', '.join(skipped)}" if skipped else "") + ".")
PY
bash "$(dirname "$0")/dev-demo-changed-files.sh" "$B" || echo "ATTENZIONE: file cambiati dei commit demo non caricati" >&2
