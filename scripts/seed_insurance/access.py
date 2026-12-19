"""Incarichi e accessi della storia: programma a termine, incarico a scadenza, ruoli incompatibili, gestore di un
processo e una riorganizzazione in bozza, così che le pagine di Organizzazione abbiano qualcosa da mostrare."""
import datetime as dt

from core import quote, today
from ctx import say, section

PROGRAM = ("Programma Rinnovo Polizze", "AP-PRG-RP", "pm2", "Prodotti Vita e Danni", 180)

# unità, ruolo (chiave), persona, motivo, giorni di durata
TEMPORARY = [
    ("Sinistri", "editor", "dev3", "Supporto al rilascio della nuova liquidazione", 30),
]

# coppie di ruoli che non stanno sulla stessa persona: chi chiede un budget non lo approva
INCOMPATIBLE = [("requester", "finance")]

# area, tipo, chiave dell'oggetto, persona che lo gestisce
CONFIG_MANAGERS = [("processes", "process", "demand_standard", "demand")]

REORG = ("Sicurezza sotto Rischio e Conformità", "Proposta: la sicurezza riporta al rischio, non all'IT.",
         "Infrastruttura e sicurezza", "Rischio e Conformità", 60)


def run_access(ctx):
    section("Incarichi e accessi")
    roles = {r.get("key"): r.get("id") for r in ctx.items("/admin/roles") if r.get("key")}
    program(ctx)
    temporary(ctx, roles)
    incompatible(ctx, roles)
    config_managers(ctx)
    reorg(ctx)


def program(ctx):
    name, code, manager, parent, days = PROGRAM
    if any(u.get("name") == name for u in ctx.items("/org/units?q=" + quote(name))):
        return
    ends = (today() + dt.timedelta(days=days)).isoformat()
    made = ctx.api.call("POST", "/org/units", {"name": name, "kind": "program", "code": code, "expires_on": ends,
                                               "manager_id": ctx.person(manager), "parent_id": ctx.units.get(parent)}, soft=True)
    if made:
        ctx.units[name] = made.get("id", "")
        say(f"  creato {name}, fino al {ends}")


def temporary(ctx, roles):
    for unit, role, who, reason, days in TEMPORARY:
        unit_id, role_id = ctx.units.get(unit), roles.get(role)
        if not unit_id or not role_id:
            ctx.api.note(f"incarico a scadenza {role} su «{unit}» saltato: unità o ruolo assenti")
            continue
        held = ctx.items(f"/org/units/{unit_id}/assignments")
        if any(a.get("holder_id") == ctx.person(who) and a.get("role_id") == role_id and a.get("active") for a in held):
            continue
        until = (today() + dt.timedelta(days=days)).isoformat()
        ctx.api.call("POST", f"/org/units/{unit_id}/assignments",
                     {"role_id": role_id, "member_id": ctx.person(who), "reason": reason, "until": until}, soft=True)
        say(f"  {role} su {unit} a {who} fino al {until}")


def incompatible(ctx, roles):
    pairs = {tuple(sorted(p)) for p in ctx.get("/admin/role-separation").get("pairs") or []}
    for a, b in INCOMPATIBLE:
        ra, rb = roles.get(a), roles.get(b)
        if not ra or not rb:
            ctx.api.note(f"ruoli incompatibili {a}/{b} saltati: ruolo assente")
            continue
        if tuple(sorted((ra, rb))) in pairs:
            continue
        ctx.api.call("PUT", f"/admin/roles/{ra}/incompatible", {"role_ids": [rb]}, soft=True)
        say(f"  {a} e {b} incompatibili")


def config_managers(ctx):
    for area, kind, key, who in CONFIG_MANAGERS:
        owners = ctx.items(f"/config-owners?area={area}&kind={kind}&key={quote(key)}")
        if any(o.get("member_id") == ctx.person(who) for o in owners):
            continue
        ctx.api.call("POST", "/config-owners", {"area": area, "kind": kind, "key": key, "member_id": ctx.person(who)}, soft=True)
        say(f"  {who} gestisce {kind} {key}")


def reorg(ctx):
    title, note, unit, parent, days = REORG
    if any(r.get("title") == title for r in ctx.items("/org/reorgs")):
        return
    if not ctx.units.get(unit) or not ctx.units.get(parent):
        ctx.api.note(f"riorganizzazione «{title}» saltata: unità assenti")
        return
    when = (today() + dt.timedelta(days=days)).isoformat()
    ctx.api.call("POST", "/org/reorgs", {"title": title, "note": note, "effective_on": when, "moves": [
        {"unit_id": ctx.units[unit], "new_parent_id": ctx.units[parent], "close": False}]}, soft=True)
    say(f"  bozza «{title}» dal {when}")
