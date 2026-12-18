"""Valutazioni (assessment) di sicurezza, privacy e conformità sulle richieste."""
import json

from core import day, quote
from ctx import eid, ekey, say, section

# richiesta, tipo di valutazione, applicazione dell'impatto (solo per le valutazioni per impatto), fino a dove si porta
PLAN = [
    ("claims_portal", "security_review", "portal", "decided"),
    ("claims_portal", "preliminary_dpia", None, "answers"),
    ("dora", "compliance_opinion", None, "decided"),
    ("dora", "design_review", "claims", "exam"),
    ("agents_app", "security_review", "agents", "answers"),
]
PREFERRED = {"criticality": "high", "data_classification": "personal", "authentication": "sso", "secrets": "vault"}
YES = {"mfa", "encryption_at_rest", "internet_exposed", "external_users", "third_parties"}


def answer_for(q):
    kind = q.get("type")
    key = q.get("key", "")
    options = [o.get("value") for o in q.get("options") or []]
    if kind == "text":
        return "Descrizione sintetica compilata per i dati di prova di Assicurazioni Prova SPA."
    if kind == "single" and options:
        return PREFERRED.get(key) if PREFERRED.get(key) in options else options[0]
    if kind == "multi" and options:
        return options[:1]
    if kind == "yes_no":
        return key in YES
    if kind == "number":
        return q.get("min") if q.get("min") is not None else 1
    if kind == "date":
        return day(0)
    if kind == "scale":
        return 3
    return None


def answers_of(view, required_only=False):
    out = {}
    for section_ in (view.get("template") or {}).get("sections") or []:
        if section_.get("filled_by") == "team":
            continue
        for q in section_.get("questions") or []:
            if required_only and not q.get("required"):
                continue
            value = answer_for(q)
            if value is not None:
                out[q["key"]] = value
    return out


def impact_key(ctx, request_key, role):
    app = (ctx.apps.get(role) or {}).get("id")
    analysis = ctx.get(f"/demand/requests/{quote(request_key)}/analysis")
    found = next((i for i in analysis.get("impacts") or [] if i.get("application_id") == app), None)
    return (found or {}).get("key") or (found or {}).get("id")


def run_reviews(ctx):
    section("Valutazioni")
    api = ctx.api
    types = {t.get("key") for t in ctx.get("/review-config").get("types") or []}
    for local, type_key, role, goal in PLAN:
        req = ctx.requests.get(local) or {}
        rkey = req.get("key")
        if not rkey:
            continue
        if type_key not in types and not api.offline:
            api.note(f"tipo di valutazione {type_key} non configurato: salto")
            continue
        opened = ctx.get(f"/elements/{quote(rkey)}/reviews").get("items") or []
        if any(type_key in json.dumps(i) for i in opened):
            say(f"  esiste {type_key} su {rkey}")
            continue
        body = {"type": type_key}
        if role:
            impact = impact_key(ctx, rkey, role)
            if not impact and not api.offline:
                api.note(f"nessun impatto su {role} per {rkey}: salto {type_key}")
                continue
            body["impact"] = impact
        made = api.call("POST", f"/elements/{quote(rkey)}/reviews", body, soft=True)
        if not made:
            continue
        rid, ref = eid(made), ekey(made)
        say(f"  aperta {ref} · {type_key} su {rkey}")
        view = api.call("GET", f"/reviews/{ref}") or {}
        answers = answers_of(view)
        _, err = api.attempt("PUT", f"/reviews/{ref}/answers", {"answers": answers})
        if err is not None:
            api.note(f"{err}: riprovo con le sole risposte obbligatorie")
            api.call("PUT", f"/reviews/{ref}/answers", {"answers": answers_of(view, True)}, soft=True)
        if goal == "answers":
            continue
        if not ctx.transition(rid, "Inviata al team", "Questionario completato"):
            continue
        ctx.transition(rid, "In esame", "Presa in carico dal team valutatore")
        if goal == "exam":
            continue
        decide(ctx, ref, type_key)


def decide(ctx, ref, type_key):
    api = ctx.api
    outcome = "favorable"
    if type_key == "security_review":
        outcome = "favorable_with_directives"
        api.call("POST", f"/reviews/{ref}/prescriptions", {
            "text": "Attivare l'autenticazione a più fattori per gli utenti interni prima del rilascio al pubblico.",
            "category": "Sicurezza"}, soft=True)
    api.call("POST", f"/reviews/{ref}/decision", {
        "outcome": outcome, "note": "Esito dei dati sintetici di prova.", "reason": "Valutazione conclusa nei dati sintetici di prova"}, soft=True)
