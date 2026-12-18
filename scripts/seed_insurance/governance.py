"""Organi di governo (comitato investimenti, CAB), sedute con ordine del giorno e change."""
from core import day, stamp
from ctx import eid, ekey, say, section
from people import app_key

CAB_NAME = "Comitato modifiche (CAB)"
CAB_EMERGENCY_NAME = "CAB di emergenza"

CHANGES = [
    dict(local="portal_24", title="Rilascio 2.4 del portale clienti: caricamento dei documenti di sinistro", cls="Normale",
         impact="Alto", exposure="Alto", apps=["portal", "claims"], start=2, hours=3,
         deploy="Rilascio a fasi sull'ambiente di produzione con attivazione per il 10% dei clienti, poi per tutti.",
         rollback="Disattivazione del flag di caricamento e ritorno alla versione 2.3 entro trenta minuti.", target="cab_approved"),
    dict(local="tls", title="Rinnovo dei certificati TLS dei servizi rivolti ai clienti", cls="Standard",
         impact="Basso", exposure="Basso", apps=["portal"], start=6, hours=1,
         deploy="Sostituzione dei certificati dal gestore dei segreti, senza fermo.",
         rollback="Ripristino del certificato precedente dal gestore dei segreti.", target="standard"),
    dict(local="premium_fix", title="Correzione urgente dell'arrotondamento del premio RC Auto", cls="Emergenza",
         impact="Alto", exposure="Medio", apps=["pricing"], start=0, hours=2,
         deploy="Rilascio della correzione sul servizio di tariffazione fuori finestra.",
         rollback="Ripristino della versione precedente del servizio.", target="emergency"),
    dict(local="claims_db", title="Aggiornamento del database dei sinistri alla versione 16", cls="Normale",
         impact="Alto", exposure="Alto", apps=["claims", "policy"], start=9, hours=6,
         deploy="Aggiornamento con replica logica e commutazione nella finestra notturna di domenica.",
         rollback="Ritorno alla replica sulla versione precedente, mantenuta per sette giorni.", target="cab_conditions"),
    dict(local="gateway", title="Cambio del gateway di pagamento per gli incassi online", cls="Normale",
         impact="Alto", exposure="Alto", apps=["payments", "portal"], start=21, hours=4,
         deploy="Instradamento progressivo delle transazioni sul nuovo gateway, con il vecchio in parallelo.",
         rollback="Ritorno del traffico sul gateway precedente tramite configurazione.", target="cab_waiting"),
]


def body_by_kind(ctx, kind):
    return next((b for b in ctx.items("/governance/bodies") if b.get("kind") == kind and not b.get("archived")), None)


def ensure_body(ctx, name, kind, chair, members, quorum):
    found = body_by_kind(ctx, kind)
    if found:
        return found
    made = ctx.api.call("POST", "/governance/bodies", {
        "name": name, "kind": kind, "chair_id": ctx.person(chair), "quorum": quorum,
        "members": [{"member_id": ctx.person(m), "voting": True} for m in members if ctx.person(m) != ctx.person(chair)]}, soft=True)
    say(f"  creato l'organo «{name}»")
    return made or {}


def find_meeting(ctx, body_id, title):
    for m in ctx.items(f"/governance/meetings?body={body_id}"):
        if m.get("title") == title:
            return m
    return None


def hold_meeting(ctx, body, title, when, items, decisions, minutes, location):
    """Convoca la seduta e, se ci sono decisioni, la tiene: presenze, esiti, verbale approvato."""
    api = ctx.api
    existing = find_meeting(ctx, body.get("id"), title)
    if existing:
        say(f"  esiste la seduta «{title}»")
        return existing
    meeting = api.call("POST", "/governance/meetings", {
        "body_id": body.get("id"), "title": title, "scheduled_at": when, "location": location, "propose": False}, soft=True)
    if not meeting:
        return None
    mid = meeting.get("id")
    for element, purpose in items:
        api.call("POST", f"/governance/meetings/{mid}/items", {"element": element, "purpose": purpose}, soft=True)
    if not decisions:
        say(f"  seduta «{title}» fissata")
        return meeting
    api.call("POST", f"/governance/meetings/{mid}/status", {"status": "held"}, soft=True)
    detail = api.call("GET", f"/governance/meetings/{mid}") or {}
    present = [{"member_id": a.get("member_id"), "present": True} for a in detail.get("attendance") or [] if a.get("member_id")]
    if present:
        api.call("PUT", f"/governance/meetings/{mid}/attendance", {"attendance": present}, soft=True)
    for element, outcome in decisions:
        api.call("POST", f"/governance/meetings/{mid}/items/{element}/decision", outcome, soft=True)
    if minutes:
        api.call("PUT", f"/governance/meetings/{mid}/minutes", {"text": minutes}, soft=True)
        api.call("POST", f"/governance/meetings/{mid}/minutes/approve", None, soft=True)
    say(f"  seduta «{title}» tenuta, verbale approvato")
    return meeting


def run_committee(ctx):
    """Il comitato investimenti decide in seduta la richiesta DORA, che ha l'ultimo passo di approvazione a suo carico."""
    section("Comitato investimenti")
    rkey = getattr(ctx, "pending_committee", None)
    if not rkey:
        return
    body = body_by_kind(ctx, "investment_committee")
    if not body:
        ctx.api.note("nessun comitato investimenti: l'ultimo passo di approvazione resta in sospeso")
        return
    detail = ctx.element(rkey)
    waiting = any(s.get("decision") == "pending" for a in detail.get("approvals") or [] for s in a.get("steps") or [])
    if not waiting and not ctx.api.offline:
        say("  niente da decidere in seduta")
        return
    hold_meeting(
        ctx, body, "Comitato investimenti · adeguamento DORA", stamp(-1, 16),
        [(rkey, "decision")],
        [(rkey, {"decision": "approved", "note": "Approvato: obbligo normativo con scadenza fissata, priorità sul piano del prossimo esercizio."})],
        "Presenti il presidente, lo sponsor e il demand manager. Il comitato approva l'iniziativa di adeguamento DORA "
        "con il budget richiesto e chiede un aggiornamento trimestrale sull'avanzamento.",
        "Sala consiglio, 3° piano")
    ctx.decide(rkey, subject="stage_gate")  # se la seduta non ha chiuso il passo, lo chiude l'amministratore


def run_changes(ctx):
    section("CAB e change")
    api = ctx.api
    cab = ensure_body(ctx, CAB_NAME, "cab", "lead_platform", ["ciso", "release", "incident", "architect"], 3)
    emergency = ensure_body(ctx, CAB_EMERGENCY_NAME, "cab_emergency", "lead_platform", ["ciso", "release"], 2)
    for c in CHANGES:
        found = ctx.lookup("change", c["title"])
        if found:
            ctx.changes[c["local"]] = {"id": found["id"], "key": found["key"]}
            say(f"  esiste {found['key']} · {c['title']}")
            continue
        body = {
            "title": c["title"], "class": c["cls"], "applications": [k for k in (app_key(ctx, a) for a in c["apps"]) if k],
            "window_start": stamp(c["start"], 21), "window_end": stamp(c["start"], 21 + c["hours"]),
            "fields": {"impatto_change": c["impact"], "esposizione_change": c["exposure"],
                       "istruzioni_deploy": c["deploy"], "strategia_rollback": c["rollback"], "giorni_osservazione": 3}}
        if c["cls"] == "Standard":
            body["fields"]["modello_standard"] = "Rinnovo certificati TLS"
        made = api.call("POST", "/changes", body)
        ctx.remember("change", c["title"], made)
        # La risposta è la vista del change: il suo «id» è del change, non dell'elemento dei passaggi.
        element = ctx.get(f"/elements/{ekey(made)}").get("element") or {}
        ctx.changes[c["local"]] = {"id": element.get("id", ""), "key": ekey(made)}
        say(f"  creato {ekey(made)} · {c['title']}")
    link_requests(ctx)
    for c in CHANGES:
        ref = ctx.changes.get(c["local"])
        if not ref:
            continue
        state = ctx.state_of(ref["id"])
        if state not in ("Registrato", ""):
            continue
        if c["target"] == "standard":
            ctx.transition(ref["id"], "Autorizzato", "Modello standard di rinnovo certificati: autorizza il responsabile dell'applicazione")
            continue
        ctx.transition(ref["id"], "In autorizzazione", "")
        if c["target"] == "emergency":
            ctx.decide(ref["id"], comment="Approvazione d'urgenza: la correzione evita premi errati sulle nuove polizze.")
    cab_meetings(ctx, cab)


def link_requests(ctx):
    pairs = [("portal_24", "claims_portal"), ("claims_db", "fraud")]
    for change, request in pairs:
        ch, rq = ctx.changes.get(change), ctx.requests.get(request)
        if ch and rq and ch.get("key") and rq.get("key"):
            ctx.api.call("PATCH", f"/devsecops/changes/{ch['key']}", {"request": rq["key"]}, soft=True)


def cab_meetings(ctx, cab):
    ch = ctx.changes
    if not cab:
        return
    hold_meeting(
        ctx, cab, "CAB · seduta ordinaria del mese", stamp(-2, 15),
        [(ch["portal_24"]["key"], "decision"), (ch["claims_db"]["key"], "decision")] if "portal_24" in ch and "claims_db" in ch else [],
        [(ch["portal_24"]["key"], {"decision": "approved", "note": "Piano di rilascio e rollback adeguati, finestra concordata con le agenzie."}),
         (ch["claims_db"]["key"], {"decision": "approved_with_conditions", "note": "Approvato con condizioni.",
                                   "conditions": "Prova di commutazione completa in preproduzione prima della finestra.",
                                   "condition_items": [{"text": "Prova di commutazione in preproduzione", "owner_id": ctx.person("lead_platform"), "due": day(5)}]})]
        if "portal_24" in ch and "claims_db" in ch else [],
        "Presenti il presidente e i componenti. Il CAB approva il rilascio 2.4 e autorizza l'aggiornamento del database "
        "subordinandolo a una prova di commutazione in preproduzione.", "Sala riunioni IT")
    if "gateway" in ch:
        hold_meeting(ctx, cab, "CAB · seduta del prossimo mese", stamp(6, 15), [(ch["gateway"]["key"], "decision")], [], "", "Sala riunioni IT")
