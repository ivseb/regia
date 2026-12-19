"""Argomenti, accesso e ordine dei passi dello script di dati sintetici."""
import argparse
import getpass
import os

from core import Api, Stop, today, verify
from ctx import Ctx, section
import access
import demand
import devsecops
import governance
import grc
import people
import projects
import reviews
import risk
import work

PASSWORD_VAR = "REGIA_SEED_PASSWORD"

# nome del gruppo di passi -> funzioni, nell'ordine in cui girano
STEPS = [
    ("people", [people.run_people, people.run_units, people.run_unit_assignments, people.run_teams, people.run_applications]),
    ("access", [access.run_access]),
    ("demand", [demand.run_demand, governance.run_committee]),
    ("projects", [projects.run_projects]),
    ("work", [work.run_work, work.run_hours]),
    ("risk", [risk.run_providers, risk.run_risks, risk.run_incidents]),
    ("change", [governance.run_changes]),
    ("devsecops", [devsecops.run_releases, devsecops.run_vulnerabilities, devsecops.run_exceptions]),
    ("grc", [grc.run_frameworks, grc.run_controls, grc.run_evidence, grc.run_audit]),
    ("reviews", [reviews.run_reviews]),
]
GROUPS = [name for name, _ in STEPS]


def parse():
    parser = argparse.ArgumentParser(description="Dati sintetici per «Assicurazioni Prova SPA». Senza --apply non scrive nulla.")
    parser.add_argument("--url", help="Indirizzo dell'istanza, per esempio https://regia-test.sbhouse.it")
    parser.add_argument("--slug", default="assicurazioni-prova", help="Identificativo dell'organizzazione (deve contenere «demo» o «prova»)")
    parser.add_argument("--admin", help="Email dell'amministratore dell'organizzazione")
    parser.add_argument("--apply", action="store_true", help="Esegue le scritture. Senza, legge soltanto e stampa cosa creerebbe")
    parser.add_argument("--offline", action="store_true", help="Non si collega a nulla: stampa le chiamate con dati finti")
    parser.add_argument("--only", help="Solo questi gruppi, separati da virgola: " + ", ".join(GROUPS))
    parser.add_argument("--skip", help="Salta questi gruppi, separati da virgola")
    parser.add_argument("--enable-dora", action="store_true", help="Accende la normativa DORA se è spenta, per classificare gli incidenti gravi")
    parser.add_argument("--allow-email", action="store_true", help="Procede anche se l'istanza può inviare email (le persone create ricevono un link)")
    args = parser.parse_args()
    if not args.offline and not (args.url and args.admin):
        parser.error("--url e --admin sono obbligatori (salvo con --offline)")
    return args


def chosen(args):
    only = {s.strip() for s in (args.only or "").split(",") if s.strip()}
    skip = {s.strip() for s in (args.skip or "").split(",") if s.strip()}
    unknown = (only | skip) - set(GROUPS)
    verify(not unknown, "Gruppi sconosciuti: " + ", ".join(sorted(unknown)))
    return [g for g in GROUPS if (not only or g in only) and g not in skip]


def login(api, args):
    password = os.environ.get(PASSWORD_VAR) or getpass.getpass("Password dell'amministratore ")
    me, err = api.attempt("POST", "/auth/login", {"email": args.admin, "password": password})
    verify(err is None, f"Accesso non riuscito ({err})")
    org = next((t for t in me.get("tenants", []) if t["slug"] == args.slug), None)
    verify(org, f"Organizzazione «{args.slug}» non disponibile per questo accesso.")
    verify(any(k in (args.slug + " " + org["name"]).lower() for k in ("demo", "prova")), "Solo organizzazioni di prova.")
    initial = (me.get("active_tenant") or {}).get("tenant_id")
    if initial != org["tenant_id"]:
        api.call("POST", "/me/tenant", {"tenant_id": org["tenant_id"]})
    current = api.call("GET", "/me")["active_tenant"]
    verify(current["tenant_id"] == org["tenant_id"], "Organizzazione attiva inattesa.")
    return org, initial, initial != org["tenant_id"]


def check_email(ctx, args):
    directory = ctx.get("/admin/members?q=assicurazioni-prova.test")
    if directory.get("email_available") and ctx.api.apply and not args.allow_email:
        raise Stop("L'istanza può inviare email: le persone create riceverebbero un invito. Usa --allow-email se è voluto.")


def hydrate(ctx):
    """Rilegge dall'istanza ciò che i passi non eseguiti avrebbero creato, così --only funziona da solo."""
    for r in demand.REQUESTS:
        if r["local"] not in ctx.requests:
            found = ctx.lookup("business_request", r["title"])
            if found:
                ctx.requests[r["local"]] = {"id": found["id"], "key": found["key"]}
    for local in projects.PROJECTS:
        req = ctx.requests.get(local)
        if req and local not in ctx.projects:
            proj = ctx.get(f"/demand/requests/{req['key']}/project").get("project")
            if proj:
                ctx.projects[local] = {"id": proj.get("id"), "key": proj.get("key")}
    for c in governance.CHANGES:
        found = ctx.lookup("change", c["title"])
        if found and c["local"] not in ctx.changes:
            ctx.changes[c["local"]] = {"id": found["id"], "key": found["key"]}
    for item in risk.RISKS:
        found = ctx.lookup("risk", item[1])
        if found and item[0] not in ctx.risks:
            ctx.risks[item[0]] = {"id": found["id"], "key": found["key"]}
    known = {p.get("name"): p for p in ctx.items("/ict/providers")}
    for key, name, *_ in risk.PROVIDERS:
        if name in known and key not in ctx.providers:
            ctx.providers[key] = {"key": known[name].get("key", ""), "id": known[name].get("id", "")}


def main():
    args = parse()
    api = None
    initial, switched = None, False
    try:
        groups = chosen(args)
        api = Api(args.url or "https://offline.invalid", args.apply, args.offline)
        if not args.offline:
            org, initial, switched = login(api, args)
            print("Organizzazione", org["name"])
        mode = "OFFLINE (nessuna connessione)" if args.offline else ("SCRITTURA" if api.apply else "SOLA LETTURA (aggiungi --apply per scrivere)")
        print("Modalità:", mode, "· gruppi:", ", ".join(groups), "· data", today().isoformat())
        ctx = Ctx(api, args)
        check_email(ctx, args)
        for fn in dict(STEPS)["people"]:
            fn(ctx)
        hydrate(ctx)
        for name, fns in STEPS:
            if name != "people" and name in groups:
                for fn in fns:
                    fn(ctx)
        summary(api)
    except Stop as ex:
        raise SystemExit(f"Interrotto: {ex}") from None
    finally:
        if api and not args.offline and len(api.jar):
            if switched and initial:
                api.attempt("POST", "/me/tenant", {"tenant_id": initial})
            api.attempt("POST", "/auth/logout")


def summary(api):
    section("Riepilogo")
    print(f"  chiamate di scrittura {'eseguite' if api.apply else 'previste'}: {api.writes}")
    if api.warnings:
        print(f"  note da controllare: {len(api.warnings)}")
        for w in api.warnings:
            print("   -", w)


if __name__ == "__main__":
    main()
