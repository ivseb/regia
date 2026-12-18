"""Progetti nati dalle richieste approvate: ruoli, piano con milestone e attività, scadenza, stato di avanzamento."""
import datetime as dt

from core import day
from ctx import eid, ekey, say, section
from people import app_id, team_id

PROJECT_PATH = ["Disegno", "In pianificazione", "In attesa del business", "In esecuzione"]

# richiesta -> progetto della storia
PROJECTS = {
    "claims_portal": dict(
        manager="pm1", deadline=day(190), state="In esecuzione",
        milestones=[("Requisiti e disegno approvati", -20, True), ("Prima versione per i clienti pilota", 55, False),
                    ("Apertura a tutti i clienti Auto", 150, True)],
        packages=[("Integrazione con il motore di liquidazione", "claims", 90, -10, 70),
                  ("Archivio documenti dei sinistri", "claims", 40, 20, 90)],
        extra=[("Formazione dei liquidatori e delle agenzie", None, 25, 100, 150)],
        activities=[("Analisi dei processi di denuncia", -40, -15), ("Prototipo dell'area di caricamento", -10, 25),
                    ("Prove di carico sulle API", 60, 85)],
        report=dict(overall="amber", schedule="amber", cost="green", scope="green", risk="amber",
                    sections=dict(summary="Il disegno è approvato e lo sviluppo procede; l'integrazione con il motore di liquidazione ha due settimane di ritardo.",
                                  done="Disegno approvato, ambiente di prova pronto, primi tre servizi di denuncia sviluppati.",
                                  next="Chiudere l'integrazione con la liquidazione, avviare l'archivio documenti, preparare il pilota.",
                                  risks="Dipendenza dal team del motore di liquidazione, impegnato sul rilascio trimestrale.",
                                  decisions="Serve confermare i dieci clienti pilota entro fine mese."))),
    "dora": dict(
        manager="pm2", deadline=day(215), state="In pianificazione",
        milestones=[("Registro delle informazioni compilato", 90, True), ("Primo ciclo di test di resilienza", 150, True),
                    ("Notifiche all'autorità in esercizio", 200, True)],
        packages=[("Registro dei fornitori ICT", "policy", 80, 10, 100), ("Flusso di notifica degli incidenti", "claims", 60, 40, 140)],
        extra=[("Piano dei test di resilienza operativa", None, 50, 60, 170)],
        activities=[("Censimento dei contratti con i fornitori", 10, 50), ("Mappatura dei servizi critici", 30, 80)],
        report=None),
}


def phase_of(plan, hint):
    phases = plan.get("phases") or []
    for p in phases:
        if hint and hint.lower() in p.get("name", "").lower():
            return p["id"]
    return phases[0]["id"] if phases else ""


def run_projects(ctx):
    section("Progetti")
    api = ctx.api
    for local, spec in PROJECTS.items():
        req = ctx.requests.get(local) or {}
        rkey = req.get("key")
        if not rkey:
            continue
        found = ctx.get(f"/demand/requests/{rkey}/project").get("project")
        if not found:
            state = ctx.state_of(req["id"])
            if ctx.meaning(req["id"]) in ("approved", "execution", "done") or api.offline:
                made = api.call("POST", f"/demand/requests/{rkey}/project", {"manager_id": ctx.person(spec["manager"]), "business_owner_id": ctx.person("digital")}, soft=True)
                found = (made or {}).get("project")
            else:
                api.note(f"{rkey} è in «{state}»: il progetto nascerà all'approvazione (ripeti lo script dopo la decisione del comitato)")
                continue
        pid, pkey = eid(found), ekey(found)
        ctx.projects[local] = {"id": pid, "key": pkey}
        say(f"  progetto {pkey} da {rkey}")
        api.call("PUT", f"/elements/{pid}/stakeholders/project_manager",
                 {"member_id": ctx.person(spec["manager"]), "replace": True, "reason": "Assegnazione del project manager"}, soft=True)
        api.call("PUT", f"/projects/{pkey}/deadline", {"deadline": spec["deadline"]}, soft=True)
        build_plan(ctx, local, spec, pkey)
        # Le fasi che il processo dei progetti dell'organizzazione non ha si saltano (ctx.advance).
        ctx.advance(pid, PROJECT_PATH, spec["state"], "Avvio del progetto")
        if spec["report"]:
            status_report(ctx, pkey, spec["report"])


def build_plan(ctx, local, spec, pkey):
    api = ctx.api
    plan = ctx.get(f"/projects/{pkey}/plan")
    have = {(i.get("kind"), i.get("title")): i for i in plan.get("items") or []}
    wp_by_app = {i.get("application_id"): i for i in plan.get("items") or [] if i.get("kind") == "work_package" and i.get("application_id")}
    parents = []
    for title, role, effort, start, end in spec["packages"]:
        app = app_id(ctx, role)
        if app in wp_by_app:  # il work package dell'impatto nasce già con l'approvazione
            parents.append(wp_by_app[app]["id"])
            continue
        if ("work_package", title) in have:
            parents.append(have[("work_package", title)]["id"])
            continue
        made = api.call("POST", f"/projects/{pkey}/items", {
            "kind": "work_package", "title": title, "phase_id": phase_of(plan, "realizz"), "delivery_mode": "agile",
            "team_id": team_id(ctx, ctx.app_team.get(role, "")), "application_id": app, "estimate_effort_days": float(effort),
            "start": day(start), "end": day(end)}, soft=True)
        parents.append(eid(made))
    for title, _role, effort, start, end in spec["extra"]:
        if ("work_package", title) not in have:
            api.call("POST", f"/projects/{pkey}/items", {
                "kind": "work_package", "title": title, "phase_id": phase_of(plan, "rilascio"), "delivery_mode": "waterfall",
                "estimate_effort_days": float(effort), "start": day(start), "end": day(end)}, soft=True)
    for i, (title, start, end) in enumerate(spec["activities"]):
        parent = parents[i % len(parents)] if parents else ""
        if parent and ("plan_activity", title) not in have:
            api.call("POST", f"/projects/{pkey}/items", {"kind": "plan_activity", "title": title, "parent_id": parent,
                                                         "start": day(start), "end": day(end)}, soft=True)
    for title, offset, contractual in spec["milestones"]:
        if ("milestone", title) not in have:
            made = api.call("POST", f"/projects/{pkey}/items", {
                "kind": "milestone", "title": title, "phase_id": phase_of(plan, "rilascio" if offset > 100 else "realizz"),
                "date": day(offset), "contractual": contractual}, soft=True)
            if made and offset < 0:
                ctx.transition(eid(made), "Raggiunta", "Approvazione del comitato di progetto")


def status_report(ctx, pkey, spec):
    api = ctx.api
    period_end = day(-((dt.date.today().weekday() - 4) % 7))  # ultimo venerdì
    if any(r.get("period_end") == period_end for r in ctx.items(f"/projects/{pkey}/status-reports")):
        return
    made = api.call("POST", f"/projects/{pkey}/status-reports", {"period_end": period_end}, soft=True)
    if not made:
        return
    rid = made.get("id")
    body = {"version": made.get("version", 1), "period_end": period_end, **{k: v for k, v in spec.items()}}
    if api.call("PATCH", f"/project-reports/{rid}", body, soft=True):
        api.call("POST", f"/project-reports/{rid}/submit", None, soft=True)
        say(f"  stato di avanzamento inviato per il {period_end}")
