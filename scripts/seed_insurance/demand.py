"""Richieste di demand in fasi diverse, con impatti, requisiti di business, budget e approvazioni."""
from core import day, quote
from ctx import eid, ekey, say, section
from people import app_id, team_id

ORDER = ["Bozza", "Inviata", "Triage", "Valutazione", "Prioritizzazione", "Approvazione", "Pianificazione", "In esecuzione", "Chiusa"]

# local, titolo, descrizione, driver, obbligatoria, scadenza normativa, stima (min, max in euro, giornate),
# sponsor, referente di business, unità, fase da raggiungere, impatti (ruolo app, tipo di modifica, giornate), requisiti
REQUESTS = [
    dict(local="claims_portal", title="Portale sinistri self-service per i clienti Auto",
         description="Il cliente apre e segue la denuncia di sinistro online, carica foto e documenti e vede lo stato della liquidazione senza chiamare l'agenzia.",
         driver="strategic", mandatory=False, deadline=None, desired=day(150), est=(150_000, 180_000, 420), sponsor="dir_claims",
         owner="digital", unit="Sinistri", target="In esecuzione", period=("2027-Q1", "2027-Q3"),
         impacts=[("portal", "change", 160), ("claims", "change", 140), ("iam", "config", 20)],
         requirements=[("Denuncia online completa", "Funzionale", "Il cliente denuncia un sinistro Auto con dati, foto e dinamica senza passare dall'agenzia."),
                       ("Stato della pratica in tempo reale", "Funzionale", "Ogni cambio di stato della liquidazione è visibile al cliente entro cinque minuti."),
                       ("Accessibilità", "Qualità", "L'area rispetta il livello AA delle linee guida di accessibilità.")]),
    dict(local="dora", title="Adeguamento DORA: registro dei fornitori ICT e test di resilienza",
         description="Registro delle informazioni sui fornitori ICT, piano dei test di resilienza operativa e flusso di notifica degli incidenti gravi verso l'autorità.",
         driver="regulatory", mandatory=True, deadline=day(210), desired=day(200), est=(280_000, 320_000, 610), sponsor="dir_life",
         owner="risk", unit="Rischio e Conformità", target="Pianificazione", period=("2027-Q1", "2027-Q4"),
         impacts=[("claims", "change", 120), ("policy", "change", 90), ("iam", "change", 60), ("dwh", "new", 80)],
         requirements=[("Registro delle informazioni", "Normativo", "Il registro dei contratti con fornitori ICT è esportabile nel formato richiesto dall'autorità."),
                       ("Classificazione degli incidenti", "Normativo", "Gli incidenti sono classificati come gravi o non gravi con i criteri dell'allegato tecnico."),
                       ("Piano dei test di resilienza", "Normativo", "Ogni servizio critico ha un test pianificato e documentato ogni anno.")]),
    dict(local="agents_app", title="App per le agenzie: preventivatore Casa e Famiglia",
         description="Le agenzie preparano un preventivo Casa direttamente dal tablet, con i dati del cliente già in anagrafica e firma in sede.",
         driver="efficiency", mandatory=False, deadline=None, desired=day(240), est=(80_000, 95_000, 210), sponsor="dir_life",
         owner="agencies", unit="Canali e Agenzie", target="Approvazione", period=("2027-Q2", "2027-Q4"),
         impacts=[("agents", "change", 110), ("policy", "change", 60), ("pricing", "config", 20)],
         requirements=[("Preventivo offline", "Funzionale", "L'agente completa il preventivo anche senza rete e lo sincronizza al ritorno della connessione."),
                       ("Anagrafica condivisa", "Funzionale", "I dati del cliente arrivano dall'anagrafica unica, non si digitano di nuovo.")]),
    dict(local="fraud", title="Antifrode sui sinistri con analisi dei dati",
         description="Punteggio di sospetto frode su ogni denuncia, con segnalazione ai liquidatori e coda di verifica per le pratiche anomale.",
         driver="risk", mandatory=False, deadline=None, desired=day(300), est=(120_000, 140_000, 300), sponsor="dir_claims",
         owner="lead_claims", unit="Sinistri", target="Prioritizzazione", period=("2027-Q2", "2027-Q4"),
         impacts=[("claims", "change", 150), ("dwh", "change", 70)],
         requirements=[("Punteggio per ogni denuncia", "Funzionale", "Ogni denuncia riceve un punteggio entro un minuto dall'invio."),
                       ("Spiegabilità", "Qualità", "Il liquidatore vede i motivi per cui una pratica è segnalata.")]),
    dict(local="dwh_cloud", title="Migrazione del data warehouse su infrastruttura cloud",
         description="Spostamento del data warehouse direzionale su una piattaforma gestita, con ricostruzione dei flussi notturni e dei cruscotti attuariali.",
         driver="operational", mandatory=False, deadline=None, desired=day(330), est=(60_000, 110_000, None), sponsor="dir_life",
         owner="finance", unit="Finanza e Controllo", target="Valutazione", period=None,
         impacts=[("dwh", "pending", None), ("iam", "pending", None)],
         requirements=[("Nessuna perdita di storico", "Qualità", "Tutto lo storico dei sinistri e delle polizze è disponibile dopo la migrazione.")]),
    dict(local="pricing", title="Riscrittura del motore di tariffazione Auto",
         description="Sostituzione del motore tariffario con un servizio configurabile dagli attuari senza rilasci.",
         driver="strategic", mandatory=False, deadline=None, desired=day(400), est=(300_000, 380_000, 800), sponsor="dir_life",
         owner="dir_life", unit="Prodotti Vita e Danni", target="Sospesa", period=None,
         impacts=[("pricing", "new", 400)], requirements=[]),
    dict(local="esign", title="Firma elettronica avanzata sulle polizze Vita",
         description="Sottoscrizione a distanza delle polizze Vita con firma elettronica avanzata e archiviazione a norma.",
         driver="efficiency", mandatory=False, deadline=None, desired=day(260), est=(50_000, 70_000, 150), sponsor="dir_life",
         owner="dir_life", unit="Prodotti Vita e Danni", target="Triage", period=None, impacts=[], requirements=[]),
    dict(local="chatbot", title="Assistente virtuale per le domande frequenti dei clienti",
         description="Un assistente nell'area riservata risponde alle domande su coperture, scadenze e documenti e passa la mano a un operatore quando serve.",
         driver="efficiency", mandatory=False, deadline=None, desired=day(280), est=(40_000, 55_000, None), sponsor="dir_claims",
         owner="digital", unit="Canali e Agenzie", target="Inviata", period=None, impacts=[], requirements=[]),
    dict(local="restyling", title="Nuova veste grafica dell'area riservata",
         description="Aggiornamento dell'aspetto dell'area riservata clienti secondo le nuove linee del marchio.",
         driver="operational", mandatory=False, deadline=None, desired=day(200), est=(None, None, None), sponsor="digital",
         owner="digital", unit="Canali e Agenzie", target="Bozza", period=None, impacts=[], requirements=[]),
    dict(local="complaints", title="Gestione unica dei reclami verso l'autorità di vigilanza",
         description="Registro unico dei reclami con scadenze di risposta e invio all'autorità.",
         driver="regulatory", mandatory=False, deadline=None, desired=day(180), est=(70_000, 90_000, 200), sponsor="dir_claims",
         owner="compliance", unit="Rischio e Conformità", target="Respinta", period=None, impacts=[], requirements=[]),
    dict(local="letters", title="Stampa massiva delle lettere di rinnovo",
         description="Automazione della stampa delle lettere di rinnovo annuale.",
         driver="operational", mandatory=False, deadline=None, desired=day(120), est=(None, None, None), sponsor="dir_life",
         owner="agencies", unit="Prodotti Vita e Danni", target="Ritirata", period=None, impacts=[], requirements=[]),
]

TARGET_PATH = {"Respinta": "Valutazione", "Ritirata": "Inviata", "Sospesa": "Valutazione"}


def cents(euro):
    return None if euro is None else int(euro) * 100


def body_of(ctx, r):
    est_low, est_high, effort = r["est"]
    body = {"title": r["title"], "description": r["description"], "sponsor_id": ctx.person(r["sponsor"]),
            "business_owner_id": ctx.person(r["owner"]), "driver": r["driver"], "is_mandatory": r["mandatory"],
            "desired_date": r["desired"], "currency": "EUR"}
    if ctx.units.get(r["unit"]):
        body["requesting_unit_id"] = ctx.units[r["unit"]]
    if r["deadline"]:
        body["regulatory_deadline"] = r["deadline"]
    if est_low:
        body["estimate_low_cents"] = cents(est_low)
    if est_high:
        body["estimate_high_cents"] = cents(est_high)
    if effort:
        body["estimate_effort_days"] = float(effort)
    if r["period"]:
        body["period_from"], body["period_to"] = r["period"]
    return body


def ensure_request(ctx, r):
    found = ctx.lookup("business_request", r["title"])
    if found:
        return found["id"], found["key"], True
    body = body_of(ctx, r)
    with_fields = dict(body, fields={"urgenza": "Alta" if r["driver"] in ("regulatory", "risk") else "Media",
                                     "benefici_attesi": "Meno lavoro manuale, tempi di risposta più brevi e minor rischio operativo."})
    made, err = ctx.api.attempt("POST", "/demand/requests", with_fields)
    if err is not None:  # i campi personalizzati dipendono dalla configurazione dell'organizzazione
        made = ctx.api.call("POST", "/demand/requests", body)
    ctx.remember("business_request", r["title"], made)
    return eid(made), ekey(made), False


def add_impacts(ctx, r, rid, rkey):
    if not r["impacts"]:
        return
    have = {i.get("application_id") for i in ctx.get(f"/demand/requests/{quote(rkey)}/analysis").get("impacts") or []}
    for role, kind, effort in r["impacts"]:
        app = app_id(ctx, role)
        if not app or app in have:
            continue
        body = {"application_id": app, "change_kind": kind}
        team = team_id(ctx, ctx.app_team.get(role, ""))
        if team:
            body["team_id"] = team
        if effort:
            body["estimate_effort_days"] = float(effort)
            body["estimate_cost_cents"] = int(effort) * 60_000
        ctx.api.call("POST", f"/demand/requests/{quote(rkey)}/impacts", body, soft=True)
        have.add(app)


def add_requirements(ctx, r, rkey):
    if not r["requirements"]:
        return
    have = {row.get("title") for row in ctx.get(f"/elements/{quote(rkey)}/requirements").get("rows") or []}
    for title, category, text in r["requirements"]:
        if title in have:
            continue
        ctx.api.call("POST", f"/elements/{quote(rkey)}/requirements", {
            "title": title, "text": text, "category": category, "scope": "project", "verification_method": "manual",
            "verification_criterion": "Verificato in collaudo con il referente di business.", "verifier_role": "sponsor"}, soft=True)


# ---------------------------------------------------------------------------------------------
# Budget
# ---------------------------------------------------------------------------------------------
def fiscal_year(ctx):
    overview = ctx.get("/finance/overview")
    years = overview.get("fiscal_years") or []
    year = next((y for y in years if y.get("status") == "open"), None)
    if not year:
        year = ctx.api.call("POST", "/finance/fiscal-years", {
            "name": "Esercizio 2027", "start_date": "2027-01-01", "end_date": "2027-12-31", "status": "open"}, soft=True)
    cats = {c.get("code"): c["id"] for c in overview.get("categories") or [] if c.get("id")}
    return (year or {}).get("id", ""), cats


def ensure_budget(ctx, r, rkey, year_id, cats):
    est_high = r["est"][1]
    if not est_high or not year_id or not cats:
        return
    listed = ctx.items(f"/finance/budgets?element={quote(rkey)}&fiscal_year={quote(year_id)}&all=true")
    budget = next((b for b in listed if b.get("status") in ("draft", "submitted", "approved")), None)
    if budget is None:
        split = [("SVIL", 0.6), ("CONS", 0.25), ("LIC", 0.15)]
        fallback = list(cats.values())
        lines = []
        for i, (code, share) in enumerate(split):
            cat = cats.get(code) or fallback[i % len(fallback)]
            lines.append({"cost_category_id": cat, "amount_cents": int(est_high * share) * 100, "note": "Dati sintetici"})
        budget = ctx.api.call("POST", "/finance/budgets", {
            "element": rkey, "fiscal_year_id": year_id, "kind": "requested", "note": "Budget iniziale della richiesta", "lines": lines}, soft=True)
        if not budget:
            return
        budget = {"id": budget.get("id"), "status": budget.get("status", "draft")}
    if budget.get("status") == "draft":
        # Chi approva il budget può chiedere la Finanza tra le persone della richiesta: senza, l'invio si ferma.
        ctx.api.call("PUT", f"/elements/{quote(rkey)}/stakeholders/finance",
                     {"member_id": ctx.person("finance"), "replace": True, "reason": "Referente della Finanza"}, soft=True)
        ctx.api.call("POST", f"/finance/budgets/{budget['id']}/submit", None, soft=True)
        budget["status"] = "submitted"
    if budget.get("status") in ("submitted",) or ctx.api.offline:
        ctx.decide(rkey, subject="budget", comment="Budget approvato nei dati sintetici di prova")


# ---------------------------------------------------------------------------------------------
def run_demand(ctx):
    section("Richieste di demand")
    year_id, cats = fiscal_year(ctx)
    for r in REQUESTS:
        rid, rkey, existed = ensure_request(ctx, r)
        ctx.requests[r["local"]] = {"id": rid, "key": rkey}
        say(f"  {'esiste' if existed else 'creata'} {rkey or '?'} · {r['title']} -> {r['target']}")
        add_impacts(ctx, r, rid, rkey)
        add_requirements(ctx, r, rkey)
        target = r["target"]
        if target in TARGET_PATH:
            if ctx.state_of(rid) == target:
                continue
            ctx.advance(rid, ORDER, TARGET_PATH[target])
            state = ctx.state_of(rid)
            if state != target:
                ctx.transition(rid, target, "Chiusa nei dati sintetici: " + {
                    "Respinta": "duplica un'iniziativa già in corso", "Ritirata": "il richiedente la ritira",
                    "Sospesa": "in attesa della decisione sul nuovo prodotto"}[target])
            continue
        if ORDER.index(target) >= ORDER.index("Approvazione"):
            ctx.advance(rid, ORDER, "Prioritizzazione")
            ensure_budget(ctx, r, rkey, year_id, cats)
            ctx.advance(rid, ORDER, "Approvazione")
            if r["local"] == "dora":
                ctx.pending_committee = rkey  # il comitato investimenti decide in seduta (governance.py)
                ctx.decide(rkey, subject="stage_gate", stop_at="Comitato")
            elif target != "Approvazione":
                ctx.decide(rkey, subject="stage_gate")
            if target in ("In esecuzione",):
                ctx.advance(rid, ORDER, "In esecuzione")
        else:
            ctx.advance(rid, ORDER, target)

