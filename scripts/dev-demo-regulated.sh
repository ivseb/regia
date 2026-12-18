#!/usr/bin/env bash
# Pochi dati di esempio in un'organizzazione portata al modello «SDLC regolato» (solo sviluppo e prova;
# docs/development/first-setup.md): un'azienda di servizi inventata («Servizi Delta», interventi tecnici presso i
# clienti) con il processo regolato acceso e sei cose che lo fanno vedere vivo:
#   1. un progetto grande a metà, con i documenti del piano e un cancello bloccato;
#   2. un correttivo rilasciato con un change standard (autorizzato da un modello approvato dal CAB);
#   3. una CVE critica gestita con un change d'emergenza;
#   4. una campagna di demand aperta;
#   5. una prenotazione della Design Authority;
#   6. gli indicatori con i valori calcolati.
# Uso: scripts/dev-demo-regulated.sh <url> <slug>  — dopo «regia tenant apply-model --slug <slug> --model regulated_sdlc»
# e dopo dev-seed.sh (che dà all'organizzazione le persone). Accede come admin@demo.test e come gli altri account di prova.
# Deve stare sotto i 60 secondi: gira anche all'avvio di ogni giro e2e.
set -euo pipefail
B=${1:?uso: dev-demo-regulated.sh <url> <slug>}; S=${2:?uso: dev-demo-regulated.sh <url> <slug>}
PW=${REGIA_DEV_PASSWORD:-'prova-locale-2026!'}
python3 - "$B" "$S" "$PW" <<'PY'
import atexit, datetime as dt, http.cookiejar, json, sys, urllib.error, urllib.request

base, slug, pw = sys.argv[1], sys.argv[2], sys.argv[3]
today = dt.date.today()
now = dt.datetime.now(dt.timezone.utc).replace(microsecond=0)


def iso(t):
    return t.isoformat().replace("+00:00", "Z")


class Sess:
    """Una persona che accede all'organizzazione."""

    def __init__(self, user):
        self.web = urllib.request.build_opener(urllib.request.HTTPCookieProcessor(http.cookiejar.CookieJar()))
        me = self.call("POST", "/api/v1/auth/login", {"email": f"{user}@demo.test", "password": pw})
        self.initial = (me.get("active_tenant") or {}).get("tenant_id")  # l'organizzazione in cui l'account entrava prima
        ten = next((t["tenant_id"] for t in me["tenants"] if t["slug"] == slug), None)
        if not ten:
            sys.exit(f"Organizzazione «{slug}» assente per {user}@demo.test")
        self.call("POST", "/api/v1/me/tenant", {"tenant_id": ten})
        self.member = self.call("GET", "/api/v1/me")["active_tenant"]["member_id"]

    def call(self, method, path, body=None, tol=False, token=None, quiet=False):
        data = None if body is None else json.dumps(body).encode()
        req = urllib.request.Request(base + path, data=data, method=method, headers={"Content-Type": "application/json"})
        opener = self.web
        if token:
            req.add_header("Authorization", "Bearer " + token)
            opener = urllib.request.build_opener()
        try:
            with opener.open(req) as r:
                raw = r.read()
                return json.loads(raw) if raw else {}
        except urllib.error.HTTPError as e:
            detail = e.read().decode(errors="replace")
            if tol:
                if quiet:
                    return {"_error": e.code, "_detail": detail}
                print(f"    (tollerato) {method} {path}: HTTP {e.code} {detail[:200]}")
                return {"_error": e.code}
            sys.exit(f"{method} {path}: HTTP {e.code} {detail[:500]}")


_sessions = {}


def restore_tenants():
    """Cambiare organizzazione ricorda l'ultima usata: a fine lavoro ogni account torna dove entrava, così gli accessi
    dall'interfaccia (e le prove) trovano la loro organizzazione di sempre."""
    for s in _sessions.values():
        if s.initial:
            s.call("POST", "/api/v1/me/tenant", {"tenant_id": s.initial}, tol=True, quiet=True)


atexit.register(restore_tenants)


def who(user):
    if user not in _sessions:
        _sessions[user] = Sess(user)
    return _sessions[user]


def step(msg):
    print("  " + msg)


admin = who("admin")
people = {m["display_name"]: m["id"] for m in admin.call("GET", "/api/v1/members")["items"]}
P = lambda name: people[name]

TITLE_BIG = "Pianificazione digitale degli interventi"
if any(e["title"] == TITLE_BIG for e in admin.call("GET", "/api/v1/elements?q=Pianificazione%20digitale")["items"]):
    print(f"Organizzazione «{slug}»: dati di esempio già presenti.")
    sys.exit(0)


def decide_all(user, element):
    """Chi può decide, uno dopo l'altro, i passi di approvazione ancora aperti dell'elemento."""
    s = who(user)
    for _ in range(6):
        el = s.call("GET", "/api/v1/elements/" + element)
        todo = [st["id"] for a in el["approvals"] if a["status"] == "pending" for st in a["steps"] if st["decision"] == "pending" and st["can_decide"]]
        if not todo:
            return
        s.call("POST", f"/api/v1/approvals/steps/{todo[0]}/decision", {"decision": "approved", "comment": "Va bene."}, tol=True)


# ---------------------------------------------------------------------------------------------------------
# Base: squadre, applicazioni, organi, spazio dei documenti
# ---------------------------------------------------------------------------------------------------------
admin.call("POST", "/api/v1/teams", {"name": "Operazioni sul campo", "lead_id": P("Paolo Riva")}, tol=True)
admin.call("POST", "/api/v1/teams", {"name": "Servizi ai clienti", "lead_id": P("Anna Moretti")}, tol=True)
admin.call("POST", "/api/v1/architecture/applications/import", {"csv": "codice,nome,team,criticita\n"
    "PIAN,Pianificazione interventi,Operazioni sul campo,alta\n"
    "FATT,Fatturazione e incassi,Servizi ai clienti,media\n"
    "CLIE,Portale clienti,Servizi ai clienti,alta\n"
    "MAG,Magazzino ricambi,Operazioni sul campo,bassa\n"})
for code, owner in (("PIAN", "Paolo Riva"), ("FATT", "Anna Moretti"), ("CLIE", "Anna Moretti"), ("MAG", "Paolo Riva")):
    admin.call("PUT", f"/api/v1/elements/{code}/stakeholders/application_owner", {"member_id": P(owner), "replace": True}, tol=True)

bodies = {b["kind"]: b for b in admin.call("GET", "/api/v1/governance/bodies")["items"]}


def staff(kind, chair, secretary, members):
    b = bodies[kind]
    ids = {P(n) for n in members} | {P(chair)}
    mem = [{"member_id": i, "voting": True} for i in ids] + ([{"member_id": P(secretary), "voting": False}] if P(secretary) not in ids else [])
    body = {"name": b["name"], "kind": b["kind"], "chair_id": P(chair), "secretary_id": P(secretary), "quorum": 1, "members": mem}
    if kind == "architecture_board":
        body.update({"bookable": True, "slot_minutes": 40, "outcome_days": 5})
    if kind == "cab":
        body.update({"auto_agenda": True, "sample_size": 2})
    admin.call("PATCH", "/api/v1/governance/bodies/" + b["id"], body, tol=True)


staff("cab", "Davide Costa", "Irene Fabbri", ["Elena Conti", "Giulia Sala", "Paolo Riva"])
staff("cab_emergency", "Davide Costa", "Irene Fabbri", ["Giulia Sala"])
staff("architecture_board", "Elena Conti", "Marco Gallo", ["Giulia Sala", "Paolo Riva"])
staff("investment_committee", "Marta Ferri", "Davide Costa", ["Sara Villa"])
step("squadre, applicazioni e organi pronti")

# Lo spazio dei documenti del piano documentale: senza, il piano non crea i documenti.
admin.call("POST", "/api/v1/kb/spaces", {"key": "DOC", "name": "Documentazione dei progetti"}, tol=True)
cfg = admin.call("GET", "/api/v1/projects/document-plan")
if not cfg["settings"].get("space_key"):
    cfg["settings"]["space_key"] = "DOC"
    admin.call("PUT", "/api/v1/projects/document-plan", cfg)

# ---------------------------------------------------------------------------------------------------------
# 1. Il progetto grande a metà: documenti e un cancello bloccato
# ---------------------------------------------------------------------------------------------------------
pm, sponsor, owner = who("pmo"), who("sponsor"), who("dm")
prj = admin.call("POST", "/api/v1/projects", {"title": TITLE_BIG, "template": "cascata_sdlc", "manager_id": P("Davide Costa"),
                                              "body_text": "Una piattaforma unica per assegnare, pianificare e seguire gli interventi dei tecnici presso i clienti, con l'app per i tecnici e l'integrazione con la fatturazione."})
BIG = prj["key"]
for role, name in (("business_owner", "Sara Villa"), ("sponsor", "Marta Ferri"), ("team_lead", "Paolo Riva"), ("technical_analyst", "Anna Moretti")):
    admin.call("PUT", f"/api/v1/elements/{BIG}/stakeholders/{role}", {"member_id": P(name), "replace": True, "reason": "Esempio"}, tol=True)
el = admin.call("GET", "/api/v1/elements/" + BIG)["element"]
# I dati del dossier li dichiara chi porta il progetto; la dimensione e il coinvolgimento della Design Authority
# escono dai questionari qui sotto, non si scrivono a mano.
admin.call("PATCH", "/api/v1/elements/" + el["id"], {"version": el["version"], "fields": {
    "metodologia": "Cascata", "tipo_intervento": "Prodotto nuovo", "esposizione_progetto": "Internet", "dati_personali": True,
    "usa_cloud": True, "fornitori_esterni": True}})


def run_review(rtype, compiler, team_user, outcome, note, no=()):
    """Compila il questionario aperto dalla regola (sì a tutto, salvo le domande in «no»), lo manda al team e il team decide."""
    items = who(compiler).call("GET", f"/api/v1/elements/{BIG}/reviews")["items"]
    rv = next(i for i in items if i["type_key"] == rtype)
    key = rv["key"]
    view = who(compiler).call("GET", "/api/v1/reviews/" + key)
    answers = {q["key"]: (q["key"] not in no) for sec in view["template"]["sections"] for q in sec["questions"] if q["type"] == "yes_no"}
    who(compiler).call("PUT", f"/api/v1/reviews/{key}/answers", {"answers": answers})
    who(compiler).call("POST", f"/api/v1/elements/{view['element']['id']}/transitions", {"to": "Inviata al team"})
    who(team_user).call("POST", f"/api/v1/elements/{view['element']['id']}/transitions", {"to": "In esame"})
    who(team_user).call("POST", f"/api/v1/reviews/{key}/decision", {"outcome": outcome, "note": note})
    return key


run_review("dimensione_progetto", "pmo", "architetture", "grande", "Sei sistemi coinvolti e più di duecento tecnici come utenti: è un progetto grande.", no=("dipendenze",))
run_review("coinvolgimento_da", "pmo", "architetture", "coinvolta", "Nuova piattaforma con integrazioni: serve lo statement architetturale.")
fields = admin.call("GET", "/api/v1/elements/" + BIG)["element"]["fields"]
step(f"questionari decisi: dimensione e coinvolgimento della Design Authority escono dal progetto ({fields.get('dimensione_progetto') and 'dimensione ok'})")
view = admin.call("GET", f"/api/v1/projects/{BIG}/document-plan")
step(f"progetto {BIG}: {view['required']} documenti richiesti dal piano")
phases = {p["name"]: p["id"] for p in admin.call("GET", f"/api/v1/projects/{BIG}/plan")["phases"]}
docs = {d["row_key"]: d for d in view["items"]}

BODIES = {
    "requisiti_business": "## Obiettivo\nAssegnare e pianificare gli interventi dei tecnici da un unico punto, riducendo i tempi di risposta ai clienti.\n\n## Requisiti\n- La squadra operativa vede gli interventi della settimana per zona e per competenza.\n- Il cliente riceve la fascia oraria prevista e un promemoria il giorno prima.\n- L'esito dell'intervento passa alla fatturazione senza ribattere i dati.",
    "analisi_funzionale": "## Processi\nRichiesta, assegnazione, esecuzione, chiusura e fatturazione dell'intervento.\n\n## Casi d'uso\nAssegnazione automatica, riassegnazione per assenza, intervento urgente, intervento non concluso.",
    "valutazione_impatto_privacy": "## Trattamenti\nIndirizzi e recapiti dei clienti, orari di presenza in casa, note degli interventi.\n\n## Misure\nAccesso per ruolo, conservazione limitata a ventiquattro mesi, registro degli accessi.",
    "analisi_tecnica": "## Architettura\nServizio di pianificazione con coda degli eventi, app per i tecnici con funzionamento senza rete, interfaccia verso la fatturazione.\n\n## Scelte\nBase dati relazionale, autenticazione centralizzata, rilasci per ambiente.",
    "statement_architetturale": "## Contesto\nNuovo prodotto con tre integrazioni e utenti esterni.\n\n## Scelte da condividere\nPubblicazione sull'esterno solo tramite il gateway; dati dei clienti nella regione europea.",
    "strategia_test": "## Livelli\nProve di unità, prove di integrazione con la fatturazione, collaudo con due squadre pilota.\n\n(bozza: manca la parte sulle prove di carico)",
}
USERS = ["dpo", "compliance", "architetture", "arch", "sicurezza", "devsecops", "sponsor", "dm", "lead", "pmo", "dev", "admin"]


def doc_of(row, pk):
    return next(x for x in admin.call("GET", f"/api/v1/projects/{pk}/document-plan")["items"] if x["row_key"] == row)


def write_doc(row, user, pk=None, text=None):
    d = doc_of(row, pk or BIG)
    page = who(user).call("GET", "/api/v1/kb/pages/" + d["page_key"])
    who(user).call("PUT", "/api/v1/kb/pages/" + d["page_key"], {"base_version": page["page"]["version"], "body": text or BODIES[row], "note": "Prima stesura"})
    return page["page"]["id"]


def finish_doc(row, user, pk=None, text=None):
    """Scrive il documento. Con approvatori lo manda in revisione e chi deve lo approva; senza, lo completa chi pianifica il progetto."""
    pid = write_doc(row, user, pk, text)
    d = doc_of(row, pk or BIG)
    if d["has_approver"]:
        who(user).call("POST", f"/api/v1/elements/{pid}/transitions", {"to": "In revisione"})
        for u in USERS:
            decide_all(u, d["page_key"])
    else:
        pm.call("POST", f"/api/v1/deliverables/{d['id']}/complete", {}, tol=True)


def gate(phase):
    r = pm.call("POST", f"/api/v1/plan-phases/{phases[phase]}/gate", {}, tol=True, quiet=True)
    if "_error" not in r:
        decide_all("sponsor", BIG)
    return r


finish_doc("requisiti_business", "dm")
gate("Requisiti")
finish_doc("analisi_funzionale", "dev")
finish_doc("valutazione_impatto_privacy", "dm")
gate("Analisi funzionale")
# Analisi tecnica: un documento approvato, uno in revisione, uno in bozza, due da scrivere. Il cancello non si apre.
finish_doc("analisi_tecnica", "dev")
pid = write_doc("statement_architetturale", "dev")
who("dev").call("POST", f"/api/v1/elements/{pid}/transitions", {"to": "In revisione"})
write_doc("strategia_test", "lead")
blocked = gate("Analisi tecnica")
view = admin.call("GET", f"/api/v1/projects/{BIG}/document-plan")
step(f"documenti: {view['required'] - view['missing']} pronti su {view['required']}; cancello «Analisi tecnica» bloccato ({'sì' if '_error' in blocked else 'NO: si è aperto'})")

# Work package a cascata sulle applicazioni.
teams = {t["name"]: t["id"] for t in admin.call("GET", "/api/v1/teams")["items"]}
apps = {a["code"]: a["id"] for a in admin.call("GET", "/api/v1/architecture/applications")["items"]}
for title, app, team, days in (("Motore di pianificazione", "PIAN", "Operazioni sul campo", 120), ("App per i tecnici", "PIAN", "Operazioni sul campo", 90),
                               ("Integrazione con la fatturazione", "FATT", "Servizi ai clienti", 45), ("Collegamento al magazzino ricambi", "MAG", "Operazioni sul campo", 30)):
    pm.call("POST", f"/api/v1/projects/{BIG}/items", {"kind": "work_package", "title": title, "delivery_mode": "waterfall", "team_id": teams[team],
                                                    "application_id": apps[app], "estimate_effort_days": days, "phase_id": phases["Sviluppo"]})
step("quattro work package nella fase Sviluppo")

# ---------------------------------------------------------------------------------------------------------
# 5. La prenotazione della Design Authority: finestre del martedì, il progetto grande prende la prima
# ---------------------------------------------------------------------------------------------------------
da = bodies["architecture_board"]
first = today + dt.timedelta(days=1)
admin.call("POST", f"/api/v1/governance/bodies/{da['id']}/slots", {"from": first.isoformat(), "weeks": 6, "weekday": 2, "time": "10:00", "duration": 120,
                                                                  "capacity": 3, "location": "Sala Delta 2", "link": ""})
slots = admin.call("GET", f"/api/v1/governance/bodies/{da['id']}/slots")
slots = slots["items"] if isinstance(slots, dict) else slots
free = next(s for s in slots if s["free"] > 0)
bk = pm.call("POST", f"/api/v1/governance/meetings/{free['meeting_id']}/bookings", {"element": BIG, "note": "Statement architetturale della nuova piattaforma di pianificazione: chiediamo il parere sulle tre integrazioni."})
step(f"Design Authority: {len(slots)} finestre, {BIG} prenotato per il {free['scheduled_at'][:10]}")

# ---------------------------------------------------------------------------------------------------------
# 2. Il correttivo rilasciato con un change standard
# ---------------------------------------------------------------------------------------------------------
try:
    from zoneinfo import ZoneInfo
    rome = ZoneInfo("Europe/Rome")
except Exception:  # senza database dei fusi si lavora in UTC
    rome = dt.timezone.utc


def local(day, hh, mm=0):
    return dt.datetime(day.year, day.month, day.day, hh, mm, tzinfo=rome).isoformat()


def last_weekday(wd):
    """L'ultimo giorno della settimana indicato (0 = lunedì) prima di oggi."""
    return today - dt.timedelta(days=(today.weekday() - wd) % 7 or 7)


lead, owner_app = who("lead"), who("dev")
# Il modello di change standard: lo propone un team lead, lo approva il CAB in una seduta già tenuta.
cab = bodies["cab"]
model = lead.call("POST", "/api/v1/change-models", {
    "title": "Correzioni già collaudate", "description": "Correzioni di errori di calcolo, con prove di regressione complete, rilasciate in una finestra serale.",
    "condition": "tipo_intervento: Correttivo", "valid_until": (today + dt.timedelta(days=365)).isoformat(), "sample_rate": 20,
    "window": {"days": [2, 4], "from": "20:00", "to": "23:30", "timezone": "Europe/Rome"}})
lead.call("POST", f"/api/v1/elements/{model['id']}/transitions", {"to": "In approvazione"})
meeting = pm.call("POST", "/api/v1/governance/meetings", {"body_id": cab["id"], "scheduled_at": iso(now - dt.timedelta(days=3))})
pm.call("POST", f"/api/v1/governance/meetings/{meeting['id']}/status", {"status": "convened"})
pm.call("POST", f"/api/v1/governance/meetings/{meeting['id']}/status", {"status": "held"})
pm.call("PUT", f"/api/v1/governance/meetings/{meeting['id']}/attendance", {"attendance": [{"member_id": pm.member, "present": True}]})
pm.call("POST", f"/api/v1/governance/meetings/{meeting['id']}/items/{model['key']}/decision", {"decision": "approved", "note": "Approvato per i correttivi con prove di regressione complete."})
step(f"modello di change standard {model['key']} approvato dal CAB")

CORR = "Correzione degli arrotondamenti nelle fatture"
corr = pm.call("POST", "/api/v1/projects", {"title": CORR, "template": "correttiva", "manager_id": P("Davide Costa"),
                                            "body_text": "Gli importi con più di due decimali nelle fatture dei contratti a canone vengono arrotondati in modo diverso tra fattura e incassi."})
CK = corr["key"]
for role, name in (("business_owner", "Sara Villa"), ("sponsor", "Marta Ferri")):
    admin.call("PUT", f"/api/v1/elements/{CK}/stakeholders/{role}", {"member_id": P(name), "replace": True, "reason": "Esempio"}, tol=True)
cel = admin.call("GET", "/api/v1/elements/" + CK)["element"]
admin.call("PATCH", "/api/v1/elements/" + cel["id"], {"version": cel["version"], "fields": {"metodologia": "Correttiva", "tipo_intervento": "Correttivo"}})
cdet = admin.call("GET", "/api/v1/elements/" + CK)
step(f"correttivo {CK}: processo «{cdet['process']['key']}»")


def fill_review(pk, rtype, answers, compiler, team_user, outcome, note):
    """Apre (se la regola non l'ha già fatto) la valutazione, la compila, la manda al team e il team decide."""
    items = who(compiler).call("GET", f"/api/v1/elements/{pk}/reviews")["items"]
    rv = next((i for i in items if i["type_key"] == rtype), None)
    key = rv["key"] if rv else who(compiler).call("POST", f"/api/v1/elements/{pk}/reviews", {"type": rtype})["review"]["key"]
    view = who(compiler).call("GET", "/api/v1/reviews/" + key)
    who(compiler).call("PUT", f"/api/v1/reviews/{key}/answers", {"answers": answers})
    who(compiler).call("POST", f"/api/v1/elements/{view['element']['id']}/transitions", {"to": "Inviata al team"})
    who(team_user).call("POST", f"/api/v1/elements/{view['element']['id']}/transitions", {"to": "In esame"})
    who(team_user).call("POST", f"/api/v1/reviews/{key}/decision", {"outcome": outcome, "note": note})
    return key


# Il correttivo apre solo la valutazione di sicurezza (la variante del processo la sceglie la metodologia).
fill_review(CK, "sicurezza_progetto", {"esposizione": "Interna", "dati_personali": False, "usa_cloud": False, "fornitori": False, "criticita": "media",
                                       "autenticazione": "sso", "mfa": True, "segreti": "vault", "registri": True, "test_precedenti": True,
                                       "note": "Modifica al solo calcolo degli importi: nessun cambio di accessi o di dati."},
            "pmo", "sicurezza", "favorevole", "Nessun impatto sulla sicurezza.")
for d in admin.call("GET", f"/api/v1/projects/{CK}/document-plan")["items"]:
    if not d["required"] or d["no_longer_required"]:
        continue  # i documenti del processo standard, nati prima che il progetto diventasse un correttivo
    finish_doc(d["row_key"], "dev", CK, f"## {d['name']}\nCorrezione dell'arrotondamento degli importi nelle fatture dei contratti a canone: l'importo si arrotonda una sola volta, alla fine del calcolo.")
cplan = admin.call("GET", f"/api/v1/projects/{CK}/plan")
cphases = {p["name"]: p["id"] for p in cplan["phases"]}
pm.call("POST", f"/api/v1/projects/{CK}/items", {"kind": "work_package", "title": "Arrotondamento unico degli importi", "delivery_mode": "agile", "team_id": teams["Servizi ai clienti"],
                                                  "application_id": apps["FATT"], "estimate_effort_days": 6, "phase_id": cphases["Correzione"]})
ex = pm.call("POST", f"/api/v1/elements/{corr['id']}/transitions", {"to": "In esecuzione"}, tol=True)
step(f"correttivo {CK}: valutazione di sicurezza favorevole, documenti pronti, esecuzione {'avviata' if '_error' not in ex else 'NON avviata'}")

# Il change standard: lo registra il release manager, il modello approvato lo autorizza da solo.
sat = last_weekday(3)  # giovedì scorso, dentro la finestra del modello
chg = lead.call("POST", "/api/v1/changes", {"title": "Correzione degli arrotondamenti nelle fatture 4.2.1", "class": "Standard", "applications": ["FATT"],
                                           "window_start": local(sat, 21), "window_end": local(sat, 23)})
CHG = chg["key"]
cel = admin.call("GET", "/api/v1/elements/" + CHG)["element"]
admin.call("PATCH", "/api/v1/elements/" + cel["id"], {"version": cel["version"], "fields": {
    "tipo_intervento": "Correttivo", "modello_standard": model["key"],
    "strategia_rollback": "Si rimette in linea la versione 4.2.0 dal registro delle immagini; nessuna modifica ai dati da annullare."}})
au = lead.call("POST", f"/api/v1/elements/{cel['id']}/transitions", {"to": "Autorizzato"}, tol=True)
step(f"change standard {CHG}: {'autorizzato dal modello ' + model['key'] if '_error' not in au else 'NON autorizzato'}")

# La pipeline (un token con il permesso di scrittura DevSecOps) invia controlli, SBOM, analisi e rilascio.
tok = admin.call("POST", "/api/v1/me/tokens", {"name": "Pipeline di esempio (processo regolato)", "expires_in_days": 30, "scopes": ["devsecops.write"]})["token"]


def push(kind, payload):
    return admin.call("POST", "/api/v1/devsecops/" + kind, dict(payload, format="regia.devsecops/v1"), token=tok)


def purl(n, v):
    return f"pkg:npm/{n}@{v}"


CHECKS = [{"name": n, "mode": "block", "outcome": "passed"} for n in ("test", "secrets", "cves")]


def release(service, repo, app, version, comps, change, at, vulns=(), env="prod"):
    svc = {"name": service, "repository": repo, "provider": "gitea", "url": f"https://git.example.test/{repo}", "application": app}
    commit = f"{abs(hash((service, version))) % 16**12:012x}{'cd' * 14}"
    push("check-runs", {"service": svc, "commit": commit, "ref": "main", "run_id": f"{service}-{version}", "verdict": "passed", "checks": CHECKS, "at": iso(at - dt.timedelta(hours=3))})
    push("sboms", {"service": svc, "version": version, "digest": f"sha256:{commit}{commit[:4]}",
                   "document": {"bomFormat": "CycloneDX", "specVersion": "1.5", "components": [{"type": "library", "name": n, "version": v, "purl": purl(n, v)} for n, v in comps]}})
    push("vuln-reports", {"service": svc, "version": version, "scanner": "grype", "scanned_at": iso(at - dt.timedelta(hours=2)), "vulnerabilities": list(vulns)})
    body = {"service": svc, "version": version, "commit": commit, "image": f"registry.example.test/{repo}:{version}", "digest": f"sha256:{commit}{commit[:4]}",
            "environment": env, "requested_by": "Irene Fabbri", "approved_by": "Davide Costa", "approved_at": iso(at - dt.timedelta(hours=1)),
            "release_url": f"https://git.example.test/{repo}/releases/{version}", "at": iso(at), "checks": CHECKS,
            "cves_at_release": {"critical": sum(v["severity"] == "critical" for v in vulns), "high": 0, "medium": 0, "low": 0, "fixable_critical": 0, "fixable_high": 0}}
    if change:
        body.update({"change_number": change, "change_title": "Rilascio " + version})
    return push("releases", body)


FATT_COMPS = [("express", "4.19.2"), ("decimal-esatto", "2.3.0"), ("pg", "8.11.5")]
release("fatturazione-api", "servizi-delta/fatturazione-api", "FATT", "4.2.0", FATT_COMPS, None, now - dt.timedelta(days=40))
at = dt.datetime.fromisoformat(local(sat, 21, 30)).astimezone(dt.timezone.utc)
release("fatturazione-api", "servizi-delta/fatturazione-api", "FATT", "4.2.1", FATT_COMPS, CHG, at)
v = admin.call("GET", f"/api/v1/changes/{CHG}/verifications")
for it in v.get("items", []):
    owner_app.call("PUT", f"/api/v1/changes/{CHG}/verifications", {"items": [{"id": it["id"], "outcome": "ok", "note": "Controllato il giorno dopo il rilascio."}]}, tol=True)
cid = admin.call("GET", "/api/v1/elements/" + CHG)["element"]["id"]
admin.call("PUT", f"/api/v1/elements/{cid}/stakeholders/operations_owner", {"member_id": P("Irene Fabbri"), "replace": True}, tol=True)
cel = admin.call("GET", "/api/v1/elements/" + CHG)["element"]
admin.call("PATCH", "/api/v1/elements/" + cid, {"version": cel["version"], "fields": {"esito_change": "Riuscito"}})
for st in ("Consegnato all'esercizio", "Chiuso"):
    admin.call("POST", f"/api/v1/elements/{cid}/transitions", {"to": st}, tol=True)
chg = admin.call("GET", "/api/v1/changes/" + CHG)
step(f"correttivo rilasciato: change {CHG} «{chg['state']}»")

# ---------------------------------------------------------------------------------------------------------
# 3. La CVE critica gestita con un change d'emergenza
# ---------------------------------------------------------------------------------------------------------
CLIE_COMPS = [("react", "18.3.1"), ("tessera-json", "3.1.0"), ("nginx", "1.25.4")]
CVE = {"id": "CVE-2026-90417", "package": "tessera-json", "version": "3.1.0", "purl": purl("tessera-json", "3.1.0"), "fixed_in": "3.1.2", "severity": "critical",
       "layer": "app", "exploited": True, "epss": 0.91, "summary": "Esecuzione di codice da remoto nella lettura di documenti con un campo di intestazione costruito ad arte.",
       "url": "https://vulnerabilita.example.test/CVE-2026-90417"}
dev_ops = who("devsecops")
release("portale-clienti", "servizi-delta/portale-clienti", "CLIE", "3.8.0", CLIE_COMPS, None, now - dt.timedelta(days=21))
# L'analisi giornaliera della produzione trova la CVE critica, già sfruttata nel mondo.
push("vuln-reports", {"service": {"name": "portale-clienti", "application": "CLIE"}, "version": "3.8.0", "scanner": "grype", "scanned_at": iso(now - dt.timedelta(hours=26)),
                      "environment": "prod", "vulnerabilities": [CVE]})
V = "/api/v1/devsecops/vuln"
found = [i for i in dev_ops.call("GET", V + "/items?stage=open&limit=100")["items"] if i["cve"] == CVE["id"]] if True else []
if found:
    dev_ops.call("POST", V + "/bulk", {"ids": [found[0]["id"]], "action": "take"}, tol=True)
    dev_ops.call("POST", V + "/bulk", {"ids": [found[0]["id"]], "action": "start"}, tol=True)
step(f"CVE critica {CVE['id']} sul portale clienti: {'presa in carico' if found else 'NON trovata tra le vulnerabilità aperte'}")

# Il change d'emergenza: la correzione non può aspettare la finestra serale.
em = lead.call("POST", "/api/v1/changes", {"title": "Aggiornamento di tessera-json per la CVE critica", "class": "Emergenza", "applications": ["CLIE"],
                                           "window_start": iso(now - dt.timedelta(hours=7)), "window_end": iso(now - dt.timedelta(hours=5))})
EMG = em["key"]
eid = admin.call("GET", "/api/v1/elements/" + EMG)["element"]
admin.call("PATCH", "/api/v1/elements/" + eid["id"], {"version": eid["version"], "fields": {
    "tipo_intervento": "Aggiornamento di sicurezza",
    "strategia_rollback": "Si rimette in linea la versione 3.8.0, con l'accesso ai documenti limitato dal bilanciatore finché non si ripete l'aggiornamento."}})
ask = lead.call("POST", f"/api/v1/elements/{eid['id']}/transitions", {"to": "In autorizzazione"}, tol=True)
for u in ("dev", "sicurezza", "pmo", "admin"):
    decide_all(u, EMG)
step(f"change d'emergenza {EMG}: {admin.call('GET', '/api/v1/changes/' + EMG)['state']}")

# La correzione esce in produzione fuori finestra, con il change d'emergenza; l'analisi della nuova versione non ha più la CVE.
fixed = [("react", "18.3.1"), ("tessera-json", "3.1.2"), ("nginx", "1.25.4")]
release("portale-clienti", "servizi-delta/portale-clienti", "CLIE", "3.8.1", fixed, EMG, now - dt.timedelta(hours=5, minutes=30))
after = admin.call("GET", "/api/v1/changes/" + EMG)
left = [i for i in dev_ops.call("GET", V + "/items?stage=open&limit=100")["items"] if i["cve"] == CVE["id"]]
step(f"CVE critica gestita: change {EMG} «{after['state']}», vulnerabilità ancora aperte per {CVE['id']}: {len(left)}")
# Una vulnerabilità alta ancora aperta sul magazzino: gli indicatori e il semaforo hanno qualcosa da contare.
HIGH = {"id": "CVE-2026-71288", "package": "ruote-dentate", "version": "2.0.4", "purl": purl("ruote-dentate", "2.0.4"), "fixed_in": "2.0.6", "severity": "high", "layer": "app",
        "summary": "Rifiuto del servizio con una richiesta di dimensioni anomale.", "url": "https://vulnerabilita.example.test/CVE-2026-71288"}
release("magazzino-api", "servizi-delta/magazzino-api", "MAG", "1.9.0", [("express", "4.19.2"), ("ruote-dentate", "2.0.4")], None, now - dt.timedelta(days=33), vulns=[HIGH])

# ---------------------------------------------------------------------------------------------------------
# 4. La campagna di demand dell'esercizio 2027, aperta, con tre richieste già dentro
# ---------------------------------------------------------------------------------------------------------
fy = next((y for y in admin.call("GET", "/api/v1/demand/campaigns/years")["items"] if y["name"] == "2027"), None)
if not fy:
    fy = admin.call("POST", "/api/v1/finance/fiscal-years", {"name": "2027", "start_date": "2027-01-01", "end_date": "2027-12-31", "envelope_cents": 90000000})
dm, req = who("dm"), who("richiedente")
units = [admin.call("POST", "/api/v1/org-units", {"name": n})["id"] for n in ("Operazioni sul campo", "Assistenza clienti")]
for title, desc, lo, hi in (("Mappa in tempo reale delle squadre sul territorio", "Vedere dove sono le squadre per assegnare le urgenze alla più vicina.", 180, 260),
                            ("Firma digitale del rapporto di intervento", "Il cliente firma sul tablet del tecnico e riceve subito il rapporto.", 40, 60),
                            ("Magazzino di bordo sui furgoni", "Sapere quali ricambi ci sono su ogni furgone senza chiamare il magazzino.", 90, 130)):
    r = req.call("POST", "/api/v1/demand/requests", {"title": title, "description": desc, "sponsor_id": P("Marta Ferri"), "requesting_unit_id": units[hash(title) % 2],
                                                     "driver": "strategic", "fields": {"urgenza": "Media"}})
    req.call("POST", f"/api/v1/elements/{r['id']}/transitions", {"to": "Inviata"})
    dm.call("PATCH", f"/api/v1/demand/requests/{r['id']}", {"estimate_low_cents": lo * 100000, "estimate_high_cents": hi * 100000}, tol=True)
camp = admin.call("POST", "/api/v1/demand/campaigns", {"fiscal_year_id": fy["id"], "title": "Campagna di demand 2027",
                                                       "note": "Raccolta annuale delle richieste di nuovi servizi digitali: stime entro la fine di febbraio, workshop a marzo."})
admin.call("POST", f"/api/v1/demand/campaigns/{camp['id']}/candidates", {"all": True})
for phase, days in (("raccolta", 14), ("stime", 45), ("consolidamento", 75)):
    admin.call("POST", f"/api/v1/demand/campaigns/{camp['id']}/deadlines", {"phase_key": phase, "due_on": (today + dt.timedelta(days=days)).isoformat()}, tol=True)
admin.call("POST", f"/api/v1/demand/campaigns/{camp['id']}/open")
cen = admin.call("GET", f"/api/v1/demand/campaigns/{camp['id']}/census")
step(f"campagna «{camp['title']}» aperta: {cen.get('inside_count', 0) + cen.get('over_count', 0)} richieste, plafond {cen['envelope_cents'] // 100} euro")

# ---------------------------------------------------------------------------------------------------------
# 6. Gli indicatori: si calcolano tutti, così il cruscotto ha i valori
# ---------------------------------------------------------------------------------------------------------
inds = admin.call("GET", "/api/v1/indicators")["items"]
for i in inds:
    if i["enabled"]:
        admin.call("POST", f"/api/v1/indicators/{i['key']}/compute", tol=True)
vals = admin.call("GET", "/api/v1/indicators")["items"]
step(f"indicatori: {sum(1 for i in vals if i.get('current'))} su {len(vals)} con un valore")
print("Esempio regolato: dati creati.")
PY
