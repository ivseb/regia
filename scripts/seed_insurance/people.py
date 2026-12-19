"""Persone, gruppi, unità organizzative, team e applicazioni della storia."""
import re

from core import quote, slugify, verify
from ctx import say, section

DOMAIN = "assicurazioni-prova.test"

# chiave interna, nome inventato, ruolo di sistema, tipo di membro, gruppi (esistono già dall'avvio, se il modulo è acceso)
PEOPLE = [
    ("dir_claims", "Giulia Marchetti", "viewer", "standard", []),
    ("dir_life", "Roberto Valli", "viewer", "standard", []),
    ("digital", "Chiara Benedetti", "editor", "standard", []),
    ("agencies", "Davide Conti", "requester", "requester", []),
    ("demand", "Elena Rinaldi", "editor", "standard", ["Demand management"]),
    ("pmo", "Paolo Gentili", "portfolio_manager", "standard", ["PMO"]),
    ("pm1", "Sara Longhi", "editor", "standard", []),
    ("pm2", "Marco Fontana", "editor", "standard", []),
    ("architect", "Luca Ferraris", "architect", "standard", []),
    ("lead_claims", "Anna Bruni", "editor", "standard", []),
    ("lead_platform", "Matteo Costa", "editor", "standard", []),
    ("lead_digital", "Giorgio Pellegrini", "editor", "standard", []),
    ("risk", "Francesca Moretti", "risk_manager", "standard", ["Risk management"]),
    ("compliance", "Alberto Serra", "compliance_officer", "standard", ["Compliance"]),
    ("incident", "Irene Vitale", "incident_manager", "standard", ["Incident management"]),
    ("ciso", "Stefano Greco", "editor", "standard", []),
    ("release", "Valeria Neri", "release_manager", "standard", []),
    ("finance", "Nicola Basile", "finance", "standard", []),
    ("audit", "Teresa Pagano", "auditor", "standard", []),
    ("dev1", "Simone Rossetti", "editor", "standard", []),
    ("dev2", "Martina Galli", "editor", "standard", []),
    ("dev3", "Andrea Colombo", "editor", "standard", []),
    ("dev4", "Federica Amato", "editor", "standard", []),
]

UNITS = [
    ("Sinistri", "AP-SIN", "dir_claims"),
    ("Prodotti Vita e Danni", "AP-PRD", "dir_life"),
    ("Canali e Agenzie", "AP-CAN", "digital"),
    ("Information Technology", "AP-ICT", "lead_platform"),
    ("Finanza e Controllo", "AP-FIN", "finance"),
    ("Rischio e Conformità", "AP-RIC", "risk"),
]

# nome del team, chiave della bacheca, modello, responsabile, componenti (chiave, ruolo, allocazione %)
TEAMS = [
    ("Sinistri e Liquidazione", "APSIN", "scrum", "lead_claims",
     [("dev1", "Sviluppatore", 100), ("dev2", "Sviluppatrice", 100), ("pm1", "Project manager", 30)]),
    ("Canali Digitali", "APDIG", "scrum", "lead_digital",
     [("dev3", "Sviluppatore", 100), ("dev4", "Sviluppatrice", 80), ("digital", "Product owner", 40)]),
    ("Piattaforma e Infrastruttura", "APPLT", "kanban", "lead_platform",
     [("dev1", "DevOps", 20), ("ciso", "Sicurezza", 30), ("release", "Release manager", 40)]),
]

# ruolo nella storia -> (parole che lo riconoscono nel nome o nel codice dell'applicazione, team che la gestisce)
APP_SLOTS = {
    "claims": (r"sinistr|claim", "Sinistri e Liquidazione"),
    "portal": (r"portal|clienti|area|web|customer", "Canali Digitali"),
    "agents": (r"agent|agenz|mobile|app", "Canali Digitali"),
    "policy": (r"polizz|policy|anagraf|contrat", "Sinistri e Liquidazione"),
    "payments": (r"pagam|payment|incass|billing|gateway", "Piattaforma e Infrastruttura"),
    "dwh": (r"dwh|warehouse|data|report|bi\b", "Piattaforma e Infrastruttura"),
    "iam": (r"iam|identity|access|accessi|auth|sso", "Piattaforma e Infrastruttura"),
    "pricing": (r"tarif|pric|premi|rating", "Sinistri e Liquidazione"),
}


def email_of(name):
    return f"{slugify(name)}@{DOMAIN}"


def run_people(ctx):
    section("Persone e gruppi")
    api = ctx.api
    me = ctx.get("/me")
    ctx.admin_id = (me.get("active_tenant") or {}).get("member_id", "")
    roles = {r["key"]: r["id"] for r in ctx.items("/admin/roles") if r.get("key") and not r.get("admin")}
    groups = {g["name"]: g["id"] for g in ctx.items("/admin/groups")}
    directory = ctx.get("/admin/members?q=" + quote(DOMAIN))
    existing = {m["email"].lower(): m for m in directory.get("items") or []}
    for key, name, role, kind, member_groups in PEOPLE:
        email = email_of(name)
        member = existing.get(email)
        if member:
            ctx.people[key] = member["id"]
            say(f"  esiste {name}")
        else:
            role_id = roles.get(role) or roles.get("viewer")
            if role not in roles:
                api.note(f"ruolo {role} assente: {name} riceve «viewer»")
            made = api.call("POST", "/admin/members", {
                "email": email, "display_name": name, "member_type": kind, "mode": "create",
                "role_ids": [role_id] if role_id else [], "group_ids": []})
            ctx.people[key] = made.get("member_id", "")
            say(f"  creato {name} · {role}")
        for group in member_groups:
            if group in groups and ctx.people[key]:
                api.call("POST", f"/admin/groups/{groups[group]}/members", {"member_id": ctx.people[key]}, soft=True)
            elif group not in groups:
                api.note(f"gruppo «{group}» assente: {name} non vi è inserito")


def run_units(ctx):
    section("Unità organizzative")
    for name, code, manager in UNITS:
        found = next((u for u in ctx.items("/org/units?q=" + quote(name)) if u.get("name") == name), None)
        if found:
            ctx.units[name] = found["id"]
            continue
        made = ctx.api.call("POST", "/org/units", {"name": name, "kind": "division", "code": code}, soft=True)
        if made:
            ctx.units[name] = made.get("id", "")
            ctx.api.call("PUT", f"/org/units/{made.get('id')}/members/{ctx.person(manager)}", {"role": "manager"}, soft=True)
            say(f"  creata {name}")


def run_teams(ctx):
    section("Team")
    api = ctx.api
    listed = {t["name"]: t for t in ctx.items("/teams")}
    spaces = {t["id"]: t.get("space_key") for t in ctx.items("/work/teams")}
    for name, board, model, lead, members in TEAMS:
        team = listed.get(name)
        if team:
            team_id = team["id"]
            say(f"  esiste {name}")
        else:
            # I team di sviluppo stanno sotto la divisione IT dell'organigramma.
            body = {"name": name, "lead_id": ctx.person(lead), "board_key": board, "board_model": model,
                    "parent_id": ctx.units.get("Information Technology") or None}
            made, err = api.attempt("POST", "/teams", body)
            if err is not None:  # chiave di bacheca già presa o modello assente: riprovo senza
                api.note(f"{err}: riprovo {name} senza chiave né modello")
                body.pop("board_key"), body.pop("board_model")
                made = api.call("POST", "/teams", body)
            team_id = made.get("id", "")
            say(f"  creato {name}")
        for member, role, allocation in members + [(lead, "Responsabile", 100)]:
            api.call("PUT", f"/work/teams/{team_id}/members",
                     {"member_id": ctx.person(member), "role": role, "allocation_pct": allocation, "lead": member == lead}, soft=True)
        space = spaces.get(team_id)
        if not space and not team:
            space = next((t.get("space_key") for t in ctx.items("/work/teams") if t["id"] == team_id), None)
        ctx.teams[name] = {"id": team_id, "space": space or board}


def run_applications(ctx):
    section("Applicazioni esistenti")
    apps = ctx.items("/architecture/applications?limit=200")
    verify(apps or ctx.api.offline, "Nessuna applicazione sull'istanza: lo script usa quelle esistenti e non ne crea.")
    taken = set()
    for role, (pattern, _team) in APP_SLOTS.items():
        rx = re.compile(pattern, re.I)
        pick = next((a for a in apps if a["id"] not in taken and rx.search(f"{a.get('name', '')} {a.get('code', '')}")), None)
        if pick is None:
            pick = next((a for a in apps if a["id"] not in taken), None) or (apps[len(taken) % len(apps)] if apps else None)
        if pick is None:
            continue
        taken.add(pick["id"])
        ctx.apps[role] = pick
        say(f"  {role:9} -> {pick.get('code') or pick.get('key')} · {pick.get('name')}")
    ctx.app_team = {role: APP_SLOTS[role][1] for role in ctx.apps}


def app_id(ctx, role):
    return (ctx.apps.get(role) or {}).get("id", "")


def app_key(ctx, role):
    a = ctx.apps.get(role) or {}
    return a.get("key") or a.get("code") or ""


def app_code(ctx, role):
    a = ctx.apps.get(role) or {}
    return a.get("code") or a.get("key") or ""


def team_id(ctx, name):
    return (ctx.teams.get(name) or {}).get("id", "")

