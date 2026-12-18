#!/usr/bin/env python3
"""Crea i profili di prova e controlla la copertura. Senza --apply legge soltanto la configurazione."""
import argparse
import getpass
import http.cookiejar
import json
import os
import urllib.error
import urllib.parse
import urllib.request

# Un incarico operativo a persona. La gestione del progetto nasce dall'incarico
# sull'oggetto, la firma CAB dall'organo. Nessuno riceve tenant.admin.
PEOPLE = {
    "pm": ("Sara Fiori", ["editor"]),
    "release": ("Rita Verdi", ["release_manager"]),
    "cab": ("Tommaso Sarti", ["viewer"]),
    "cab2": ("Elisa De Luca", ["viewer"]),
    "richiedente": ("Noemi Parisi", ["requester"]),
    "cumulativo": ("Paolo Locati", ["editor", "release_manager"]),
    "bia": ("Alessia Prati", ["redazione"]),
    "approvatore": ("Gabriele Serio", ["approvazione"]),
    "incidenti": ("Viola Mori", ["incident_manager"]),
    "controlli": ("Matteo Lodi", ["compliance_officer"]),
}
ROLES = {
    "redazione": ("Demo · Redazione BIA", ["element.read", "element.write", "continuity.write"]),
    "approvazione": ("Demo · Approvazione BIA", ["element.read", "continuity.approve"]),
}
DUTIES = ("continuity_write", "continuity_approve", "incident_manage", "grc_admin")


def verify(ok, message):
    if not ok:
        raise SystemExit(message)


class Session:
    def __init__(self, base):
        addr = urllib.parse.urlsplit(base)
        verify(addr.scheme == "https" or (addr.scheme == "http" and addr.hostname in ("localhost", "127.0.0.1", "::1")),
               "Serve HTTPS o un server di prova locale.")
        self.base = base.rstrip("/") + "/api/v1"
        self.http = urllib.request.build_opener(urllib.request.HTTPCookieProcessor(http.cookiejar.CookieJar()))

    def call(self, method, path, body=None):
        data = json.dumps(body).encode() if body is not None else None
        req = urllib.request.Request(self.base + path, data=data, method=method, headers={"Content-Type": "application/json"})
        try:
            with self.http.open(req, timeout=30) as resp:
                data = resp.read()
                return json.loads(data) if data else {}
        except urllib.error.HTTPError as ex:
            try:
                code = json.loads(ex.read()).get("code", "")
            except ValueError:
                code = ""
            raise SystemExit(f"{method} {path} · HTTP {ex.code} {code}") from None


def prepare(call, slug, modules, apply, coverage_only=False):
    profiles = {k: v for k, v in PEOPLE.items() if not coverage_only or k in ("bia", "approvatore", "incidenti", "controlli")}
    roles = call("GET", "/admin/roles")["items"]
    role_ids = {r["key"]: r["id"] for r in roles if r["key"] and not r["admin"]}
    domain = f"@{slug}.demo.test"
    directory = call("GET", "/admin/members?q=" + urllib.parse.quote(domain))
    people = {m["email"].lower(): m for m in directory["items"]}
    missing = [k for k in profiles if f"accessi.{k}{domain}" not in people]
    print("Profili da creare", ", ".join(missing) or "nessuno")
    if apply and missing:
        verify(not directory["email_available"], "Invio email attivo. Crea i profili solo in una demo con invio disabilitato.")
    for key, (name, permissions) in ROLES.items():
        current = next((r for r in roles if r["name"] == name), None)
        if current:
            verify(set(current["permissions"]) == set(permissions), f"Ruolo {name} diverso dall'atteso. Verifica prima di riutilizzarlo.")
            role_ids[key] = current["id"]
        elif apply:
            role_ids[key] = call("POST", "/admin/roles", {"name": name, "permissions": permissions})["id"]
    members = {}
    for key, (person, wanted) in profiles.items():
        email, name = f"accessi.{key}{domain}", f"{person} · Demo {key}"
        member = people.get(email)
        if member:
            verify(member["display_name"] == name and member["status"] == "active" and not member["admin"],
                   f"Identità esistente da verificare per {key}.")
            members[key] = member["id"]
            direct = {r["id"] for r in member["roles"] if not r.get("via_group")}
            if apply:
                verify(direct == {role_ids[k] for k in wanted}, f"Ruoli diretti diversi per {key}. Non modifico il profilo.")
        elif apply:
            payload = {"display_name": name, "mode": "create", "role_ids": [role_ids[k] for k in wanted],
                       "member_type": "requester" if key == "richiedente" else "standard", "email": email}
            members[key] = call("POST", "/admin/members", payload)["member_id"]
    if apply and not coverage_only and modules.get("projects", True):
        for who in ("pm", "cumulativo"):
            title = f"Verifica incarichi demo {who}"
            query = urllib.parse.urlencode({"q": title})
            existing = [i for i in call("GET", "/elements?" + query)["items"] if i["title"] == title and i["type"] == "project"]
            verify(len(existing) < 2, f"Più progetti con titolo {title}.")
            project = existing[0] if existing else call("POST", "/projects", {"title": title, "template": "mixed", "manager_id": members[who]})
            print("Progetto", who, project["key"])
    if modules.get("demand", True):
        bodies = [b for b in call("GET", "/governance/bodies")["items"] if b["kind"] == "cab" and not b["archived"]]
        if apply and not coverage_only and not bodies:
            bodies.append(call("POST", "/governance/bodies", {
                "name": "CAB · Verifica incarichi demo", "kind": "cab", "chair_id": members["cab"],
                "members": [{"member_id": members["cab2"], "voting": True}], "quorum": 2}))
        for body in bodies:
            voting = [m for m in body["effective"] if m["voting"]]
            present = sum(not m.get("away") for m in voting)
            print("CAB", body["name"], "votanti disponibili", present, "quorum", body["quorum_required"],
                  "assenze da verificare", len(voting) - present)
            if members.get("cab") not in {m["member_id"] for m in voting}:
                print("CAB preesistente conservato. Per la prova usa un suo componente effettivo.")
    groups = call("GET", "/admin/groups")["items"]
    for group in groups:
        if not group["system"] and not group["members"]:
            print("Gruppo senza membri diretti", group["name"])
    coverage = call("GET", "/admin/who-does-what")["items"]
    for duty in coverage:
        if duty["key"] in DUTIES:
            print(duty["key"], len(duty["holders"]), "titolari", "attivo" if duty["enabled"] else "modulo spento")
            if apply and duty["enabled"]:
                verify(duty["holders"], "Incarico scoperto " + duty["key"])


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--url", required=True)
    parser.add_argument("--slug", required=True)
    parser.add_argument("--admin", required=True)
    parser.add_argument("--apply", action="store_true")
    parser.add_argument("--coverage-only", action="store_true", help="Solo i quattro incarichi di continuità, conformità e incidenti")
    args = parser.parse_args()
    call = Session(args.url).call
    password = os.environ.get("REGIA_DEMO_PASSWORD") or getpass.getpass("Password amministratore demo ")
    me = call("POST", "/auth/login", {"email": args.admin, "password": password})
    initial = (me.get("active_tenant") or {}).get("tenant_id")
    changed = False
    try:
        org = next((t for t in me.get("tenants", []) if t["slug"] == args.slug), None)
        verify(org, "Organizzazione non disponibile.")
        verify(any(k in (args.slug + " " + org["name"]).lower() for k in ("demo", "prova")), "Solo organizzazioni di prova.")
        if initial != org["tenant_id"]:
            call("POST", "/me/tenant", {"tenant_id": org["tenant_id"]})
            changed = True
        current = call("GET", "/me")["active_tenant"]
        verify(current["tenant_id"] == org["tenant_id"], "Organizzazione attiva inattesa.")
        print("Organizzazione", org["name"])
        prepare(call, args.slug, current["modules"] or {}, args.apply, args.coverage_only)
    finally:
        if changed and initial:
            call("POST", "/me/tenant", {"tenant_id": initial})
        call("POST", "/auth/logout")


if __name__ == "__main__":
    main()
