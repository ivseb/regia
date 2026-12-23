"""Persone, gruppi, unità organizzative, team e applicazioni della storia."""
import re

from core import quote, slugify, verify
from ctx import say, section

DOMAIN = "assicurazioni-prova.test"

# chiave interna, nome inventato, ruolo di sistema, tipo di membro, gruppi (esistono già dall'avvio, se il modulo è acceso).
# Ruolo None: nessun ruolo sull'organizzazione; i direttori leggono e lavorano solo nella loro divisione,
# perché ne sono responsabili.
PEOPLE = [
    ("dir_claims", "Giulia Marchetti", None, "standard", []),
    ("dir_life", "Roberto Valli", None, "standard", []),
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

# nome, codice, responsabile, tipo, unità sopra (None = in cima all'albero). La società sta in cima, senza
# ruolo d'appartenenza: l'organizzazione è già strutturata e ognuno lavora nelle sue unità.
COMPANY = "Assicurazioni Prova"
UNITS = [
    (COMPANY, "AP", None, "company", None),
    ("Sinistri", "AP-SIN", "dir_claims", "division", COMPANY),
    ("Prodotti Vita e Danni", "AP-PRD", "dir_life", "division", COMPANY),
    ("Canali e Agenzie", "AP-CAN", "digital", "division", COMPANY),
    ("Information Technology", "AP-ICT", "lead_platform", "division", COMPANY),
    ("Finanza e Controllo", "AP-FIN", "finance", "division", COMPANY),
    ("Rischio e Conformità", "AP-RIC", "risk", "division", COMPANY),
    ("Sviluppo applicativo", "AP-SVA", "pm2", "department", "Information Technology"),
    ("Infrastruttura e sicurezza", "AP-INF", "ciso", "department", "Information Technology"),
]

# incarichi sulle unità: unità, ruolo (chiave), persona, motivo. Valgono sull'unità e su quelle sotto.
UNIT_ASSIGNMENTS = [
    ("Sviluppo applicativo", "editor", "pm1", "Project manager dei team di sviluppo applicativo"),
    ("Sinistri", "viewer", "lead_claims", "Il team dei sinistri segue le richieste della divisione"),
]

# nome del team, chiave della bacheca, modello, responsabile, componenti (chiave, ruolo, allocazione %), reparto
TEAMS = [
    ("Sinistri e Liquidazione", "APSIN", "scrum", "lead_claims",
     [("dev1", "Sviluppatore", 100), ("dev2", "Sviluppatrice", 100), ("pm1", "Project manager", 30)], "Sviluppo applicativo"),
    ("Canali Digitali", "APDIG", "scrum", "lead_digital",
     [("dev3", "Sviluppatore", 100), ("dev4", "Sviluppatrice", 80), ("digital", "Product owner", 40)], "Sviluppo applicativo"),
    ("Piattaforma e Infrastruttura", "APPLT", "kanban", "lead_platform",
     [("dev1", "DevOps", 20), ("ciso", "Sicurezza", 30), ("release", "Release manager", 40)], "Infrastruttura e sicurezza"),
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
            if role is None:
                drop_org_roles(ctx, member["id"], name)
        else:
            role_id = None if role is None else roles.get(role) or roles.get("viewer")
            if role is not None and role not in roles:
                api.note(f"ruolo {role} assente: {name} riceve «viewer»")
            made = api.call("POST", "/admin/members", {
                "email": email, "display_name": name, "member_type": kind, "mode": "create",
                "role_ids": [role_id] if role_id else [], "group_ids": []})
            ctx.people[key] = made.get("member_id", "")
            label = role or "senza ruolo sull'organizzazione"
            say(f"  creato {name} · {label}")
        for group in member_groups:
            if group in groups and ctx.people[key]:
                api.call("POST", f"/admin/groups/{groups[group]}/members", {"member_id": ctx.people[key]}, soft=True)
            elif group not in groups:
                api.note(f"gruppo «{group}» assente: {name} non vi è inserito")


def drop_org_roles(ctx, member_id, name):
    """Chi non deve avere ruoli sull'organizzazione perde quelli diretti rimasti da un giro precedente."""
    detail = ctx.get(f"/admin/members/{member_id}")
    for grant in detail.get("roles") or []:
        if grant.get("assignment_id") and not grant.get("via_group") and not grant.get("admin"):
            ctx.api.call("DELETE", f"/admin/role-assignments/{grant['assignment_id']}", soft=True)
            say(f"  tolto «{grant.get('name')}» sull'organizzazione a {name}")


def run_units(ctx):
    section("Unità organizzative")
    for name, code, manager, kind, parent in UNITS:
        found = next((u for u in ctx.items("/org/units?q=" + quote(name)) if u.get("name") == name), None)
        if found:
            ctx.units[name] = found["id"]
            if parent and not found.get("parent_id") and ctx.units.get(parent):
                # Una divisione nata prima della società sta ancora in cima: va sotto la società.
                ctx.api.call("POST", f"/org/units/{found['id']}/move", {"parent_id": ctx.units[parent]}, soft=True)
                say(f"  spostata {name} sotto {parent}")
            continue
        body = {"name": name, "kind": kind, "code": code, "manager_id": ctx.person(manager) if manager else None,
                "parent_id": ctx.units.get(parent) if parent else None}
        made = ctx.api.call("POST", "/org/units", body, soft=True)
        if made:
            ctx.units[name] = made.get("id", "")
            say(f"  creata {name}")


def run_unit_assignments(ctx):
    """Incarichi sulle unità: chi lavora su una parte dell'organizzazione ha il ruolo lì, non su tutto."""
    section("Incarichi sulle unità")
    roles = {r.get("key"): r.get("id") for r in ctx.get("/admin/roles").get("items") or []}
    for unit, role, who, reason in UNIT_ASSIGNMENTS:
        unit_id, role_id = ctx.units.get(unit), roles.get(role)
        if not unit_id or not role_id:
            ctx.api.note(f"incarico {role} su «{unit}» saltato: unità o ruolo assenti")
            continue
        held = ctx.items(f"/org/units/{unit_id}/assignments")
        if any(a.get("holder_id") == ctx.person(who) and a.get("role_id") == role_id and a.get("active") for a in held):
            continue
        ctx.api.call("POST", f"/org/units/{unit_id}/assignments",
                     {"role_id": role_id, "member_id": ctx.person(who), "reason": reason}, soft=True)
        say(f"  {role} su {unit} a {who}")


def run_teams(ctx):
    section("Team")
    api = ctx.api
    listed = {t["name"]: t for t in ctx.items("/teams")}
    spaces = {t["id"]: t.get("space_key") for t in ctx.items("/work/teams")}
    for name, board, model, lead, members, department in TEAMS:
        team = listed.get(name)
        if team:
            team_id = team["id"]
            say(f"  esiste {name}")
            place_team(ctx, team_id, name, department)
        else:
            # Ogni team sta nel suo reparto della divisione IT.
            body = {"name": name, "lead_id": ctx.person(lead), "board_key": board, "board_model": model,
                    "parent_id": ctx.units.get(department) or ctx.units.get("Information Technology") or None}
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


def place_team(ctx, team_id, name, department):
    """Un team nato prima che i team fossero unità dell'albero può essere rimasto senza padre: va nel suo reparto."""
    unit = next((u for u in ctx.items("/org/units?q=" + quote(name)) if u.get("id") == team_id), None)
    parent = ctx.units.get(department)
    if unit and parent and not unit.get("parent_id"):
        ctx.api.call("POST", f"/org/units/{team_id}/move", {"parent_id": parent}, soft=True)
        say(f"  {name} spostato sotto {department}")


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

