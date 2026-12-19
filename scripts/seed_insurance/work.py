"""Lavoro dei team (epic, storie, sprint) e ore registrate."""
import datetime as dt

from core import day, monday, quote
from ctx import eid, ekey, say, section

# team -> (titolo epic, descrizione, storie [(titolo, [attività], assegnatario, punti, stato finale)])
BOARDS = {
    "Sinistri e Liquidazione": dict(
        epic=("Portale sinistri: denuncia online", "Tutto il lavoro tecnico del portale sinistri self-service."),
        sprint=("Sprint 14 · denuncia e documenti", "Denuncia completa con caricamento documenti nell'ambiente di prova.", -9),
        stories=[("Il cliente compila la denuncia di sinistro", ["Modulo di denuncia con validazioni", "Salvataggio automatico della bozza"], "dev1", 5, "Fatto"),
                 ("Il cliente carica foto e documenti", ["Caricamento con anteprima", "Scansione antivirus dei file"], "dev2", 8, "In corso"),
                 ("Il liquidatore riceve la pratica già compilata", ["Servizio di creazione pratica nel motore di liquidazione"], "dev1", 5, "In corso"),
                 ("Il cliente vede lo stato della liquidazione", ["Linea del tempo dello stato", "Notifica per email e SMS"], "dev2", 5, "Da fare")],
        bug=("Il caricamento si blocca con foto oltre 12 MB", "dev2")),
    "Canali Digitali": dict(
        epic=("App agenti: preventivatore Casa", "Sviluppo dell'app per le agenzie."),
        sprint=("Sprint 9 · anagrafica e preventivo", "Anagrafica condivisa e primo preventivo Casa.", -3),
        stories=[("L'agente cerca il cliente in anagrafica", ["Ricerca per codice fiscale", "Cache locale dei clienti recenti"], "dev3", 5, "In corso"),
                 ("L'agente calcola il preventivo Casa", ["Chiamata al servizio di tariffazione", "Gestione dei massimali"], "dev4", 8, "Da fare")],
        bug=None),
}


def run_work(ctx):
    section("Lavoro dei team")
    api = ctx.api
    for team, spec in BOARDS.items():
        space = (ctx.teams.get(team) or {}).get("space")
        if not space:
            api.note(f"team {team} senza bacheca: salto il lavoro")
            continue
        title, text = spec["epic"]
        epic = ctx.lookup("epic", title)
        if epic is None:
            made = api.call("POST", f"/work/spaces/{space}/items", {"type": "epic", "title": title, "body_text": text,
                                                                   "assignee_id": ctx.person("lead_claims" if "Sinistri" in team else "lead_digital")}, soft=True)
            ctx.remember("epic", title, made)
            epic = {"id": eid(made), "key": ekey(made)}
        ctx.epics = getattr(ctx, "epics", {})
        ctx.epics[team] = epic
        sprint_title, goal, start = spec["sprint"]
        sprint = sprint_ref(ctx, space, sprint_title, goal, start)
        say(f"  {team}: epic {epic.get('key')}, sprint {sprint or '-'}")
        for story, tasks, who, points, final in spec["stories"]:
            st = ctx.lookup("story", story)
            if st is None:
                body = {"type": "story", "title": story, "parent": epic["id"], "assignee_id": ctx.person(who),
                        "fields": {"punti": points, "priorita": "Alta" if points >= 8 else "Normale"}}
                if sprint:
                    body["sprint"] = sprint
                made, err = api.attempt("POST", f"/work/spaces/{space}/items", body)
                if err is not None:  # i campi della bacheca possono avere altri nomi
                    body.pop("fields")
                    made = api.call("POST", f"/work/spaces/{space}/items", body, soft=True)
                ctx.remember("story", story, made)
                st = {"id": eid(made), "key": ekey(made)}
                if final != "Da fare" and st["id"]:
                    ctx.advance(st["id"], ["Da fare", "In corso", "In revisione", "Fatto"], final)
            for task in tasks:
                if ctx.lookup("task", task) is None:
                    made = api.call("POST", f"/work/spaces/{space}/items", {
                        "type": "task", "title": task, "parent": st["id"], "assignee_id": ctx.person(who),
                        "fields": {"stima": "6h"}}, soft=True)
                    ctx.remember("task", task, made)
        if spec["bug"] and ctx.lookup("bug", spec["bug"][0]) is None:
            made = api.call("POST", f"/work/spaces/{space}/items", {
                "type": "bug", "title": spec["bug"][0], "parent": epic["id"], "assignee_id": ctx.person(spec["bug"][1])}, soft=True)
            ctx.remember("bug", spec["bug"][0], made)
    share_epic(ctx)


# epic condivisa con un altro team: (team che ne è responsabile, team con cui si condivide, livello, motivo)
SHARE = ("Sinistri e Liquidazione", "Canali Digitali", "read",
         "Il portale sinistri riusa i componenti dei canali digitali: il team li segue da vicino")


def share_epic(ctx):
    """Una parte di lavoro condivisa con un'altra unità: la vede chi lavora lì, con ciò che contiene."""
    owner, other, level, reason = SHARE
    epic, unit = (getattr(ctx, "epics", {}) or {}).get(owner), (ctx.teams.get(other) or {}).get("id")
    if not epic or not epic.get("id") or not unit:
        return
    current = ctx.get(f"/elements/{epic['id']}/sharing", soft=True).get("shares") or []
    if any(s.get("unit_id") == unit for s in current):
        return
    ctx.api.call("PUT", f"/elements/{epic['id']}/shares/{unit}", {"level": level, "reason": reason}, soft=True)
    say(f"  {owner}: epic {epic.get('key')} condivisa con {other}")


def sprint_ref(ctx, space, title, goal, start):
    api = ctx.api
    backlog = ctx.get(f"/work/spaces/{space}/backlog")
    for s in (backlog.get("sprints") or []) + (backlog.get("closed") or []):
        if s.get("title") == title:
            return s.get("key") or s.get("id")
    made = api.call("POST", f"/work/spaces/{space}/sprints", {
        "title": title, "goal": goal, "start": day(start), "end": day(start + 13)}, soft=True)
    if not made:
        return ""
    ref = made.get("key") or made.get("id")
    active = any(s.get("state") == "In corso" or s.get("category") == "in_progress" for s in backlog.get("sprints") or [])
    if not active:
        api.call("POST", f"/work/sprints/{ref}/start", None, soft=True)
    return ref


# ---------------------------------------------------------------------------------------------
# Ore
# ---------------------------------------------------------------------------------------------
HOURS = [  # chi, a cosa (chiave locale del progetto/epic), ore al giorno nei giorni indicati
    ("dev1", "claims_portal", 6), ("dev2", "claims_portal", 6), ("lead_claims", "claims_portal", 2),
    ("pm1", "claims_portal", 3), ("architect", "claims_portal", 1.5), ("dev3", "dora", 4), ("pm2", "dora", 4),
    ("risk", "dora", 3), ("compliance", "dora", 2),
]


def weekdays(back):
    today = dt.date.today()
    days = [today - dt.timedelta(days=i) for i in range(1, back + 1)]
    return [d for d in sorted(days) if d.weekday() < 5]


def run_hours(ctx):
    section("Ore registrate")
    api = ctx.api
    todo = 0
    for who, local, hours in HOURS:
        proj = ctx.projects.get(local) or {}
        ref = proj.get("key")
        if not ref:
            continue
        member = ctx.person(who)
        existing = {(w.get("member_id"), w.get("work_date")) for w in ctx.items(f"/finance/work-logs?element={quote(ref)}&member={quote(member)}")}
        for d in weekdays(14):
            if (member, d.isoformat()) in existing:
                continue
            h = hours if d.weekday() != 4 else max(1, hours - 1)
            api.call("POST", "/finance/work-logs", {
                "element": ref, "member_id": member, "work_date": d.isoformat(), "hours": float(h),
                "capitalizable": local == "claims_portal", "text": "Attività di progetto"}, soft=True)
            todo += 1
    # le ore dell'amministratore passano dal foglio ore personale, una settimana alla volta
    for w in (-2, -1):
        week = monday(w)
        elements = [(ctx.projects.get(k) or {}).get("key") for k in ("claims_portal", "dora")]
        cells = [{"element": e, "date": (week + dt.timedelta(days=i)).isoformat(), "duration": "1h30" if k == 0 else "1h"}
                 for k, e in enumerate(elements) if e for i in range(5)]
        if cells:
            api.call("PUT", "/work/timesheet/cells", {"week": week.isoformat(), "cells": cells}, soft=True)
    say(f"  registrazioni nuove: {todo}")
