"""Sessione HTTP, modalità a secco e funzioni comuni dello script di dati sintetici.

Solo libreria standard, come demo-access.py. Tutte le chiamate passano da Api.call: in modalità
a secco non si apre nessuna connessione e ogni scrittura risponde con un identificativo finto.
"""
import datetime as dt
import http.cookiejar
import itertools
import json
import re
import sys
import urllib.error
import urllib.parse
import urllib.request

# Motivazione delle azioni d'ufficio (l'amministratore scavalca ruoli e cancelli): resta nel registro.
REASON = "Dati sintetici di prova per Assicurazioni Prova SPA"


class Stop(Exception):
    """Errore che ferma lo script con un messaggio leggibile."""


def verify(ok, message):
    if not ok:
        raise Stop(message)


def today():
    return dt.date.today()


def day(offset):
    """Data ISO a offset giorni da oggi (negativo = passato)."""
    return (today() + dt.timedelta(days=offset)).isoformat()


def stamp(offset_days=0, hour=10):
    """Istante RFC 3339 in UTC a offset giorni da oggi, all'ora indicata."""
    midnight = dt.datetime.combine(today() + dt.timedelta(days=offset_days), dt.time(0), tzinfo=dt.timezone.utc)
    base = midnight + dt.timedelta(hours=hour)  # ore oltre 23 passano al giorno dopo
    return base.strftime("%Y-%m-%dT%H:%M:%SZ")


def monday(offset_weeks=0):
    d = today() - dt.timedelta(days=today().weekday()) + dt.timedelta(weeks=offset_weeks)
    return d


class ApiError(Exception):
    def __init__(self, status, code, detail, method, path, body=None):
        super().__init__(f"{method} {path} · HTTP {status} {code} {detail}".strip())
        self.status, self.code, self.detail, self.method, self.path, self.body = status, code, detail, method, path, body


# Chiamate che aprono o spostano la sessione e non scrivono dati: vanno anche a secco, altrimenti
# la prova a secco non potrebbe leggere nulla.
SESSION_PATHS = ("/auth/login", "/auth/logout", "/me/tenant")
# Campi che non si stampano mai, nemmeno nella prova a secco.
SECRET_KEYS = ("password", "token", "secret")


def shown(body):
    """Il corpo di una chiamata da stampare, con i segreti nascosti."""
    if isinstance(body, dict):
        return {k: "***" if any(s in k.lower() for s in SECRET_KEYS) else shown(v) for k, v in body.items()}
    if isinstance(body, list):
        return [shown(v) for v in body]
    return body


class Api:
    def __init__(self, base, apply, offline):
        addr = urllib.parse.urlsplit(base)
        local = addr.scheme == "http" and addr.hostname in ("localhost", "127.0.0.1", "::1")
        verify(addr.scheme == "https" or local, "Serve HTTPS o un server di prova locale.")
        self.base = base.rstrip("/") + "/api/v1"
        self.apply = apply and not offline
        self.offline = offline
        self.jar = http.cookiejar.CookieJar()
        self.http = urllib.request.build_opener(urllib.request.HTTPCookieProcessor(self.jar))
        self.counter = itertools.count(1)
        self.sim_state = {}
        self.writes = 0
        self.warnings = []

    # -- chiamate -----------------------------------------------------------------------------
    def call(self, method, path, body=None, soft=False):
        """Esegue una chiamata. Le letture vanno sempre (salvo offline); le scritture solo con --apply.

        soft=True: un errore HTTP diventa una nota e la chiamata risponde None, per i passi facoltativi.
        """
        out, err = self.attempt(method, path, body)
        if err is None:
            return out
        if soft:
            self.note(f"{err} (passo saltato)")
            return None
        raise Stop(str(err))

    def attempt(self, method, path, body=None):
        """Come call, ma restituisce (risposta, errore) invece di fermarsi: serve a chi sa cosa fare dell'errore."""
        write = method != "GET" and path not in SESSION_PATHS
        simulated = bool(re.search(r"(SIM-\d|id-\d)", path))
        if write:
            self.writes += 1
        if self.offline or simulated or (write and not self.apply):
            if write:
                tag = "[a secco]" if self.offline else "[non eseguita]"
                print(f"  {tag} {method} {path} {json.dumps(shown(body), ensure_ascii=False) if body is not None else ''}".rstrip())
            return self._fake(method, path, body), None
        try:
            return self._send(method, path, body, None), None
        except ApiError as ex:
            return None, ex

    def _send(self, method, path, body, reason):
        data = json.dumps(body).encode() if body is not None else None
        headers = {"Content-Type": "application/json", "X-Regia-Reason": urllib.parse.quote(reason or REASON)}
        req = urllib.request.Request(self.base + path, data=data, method=method, headers=headers)
        try:
            with self.http.open(req, timeout=60) as resp:
                raw = resp.read()
                return json.loads(raw) if raw else {}
        except urllib.error.HTTPError as ex:
            try:
                problem = json.loads(ex.read())
            except ValueError:
                problem = {}
            raise ApiError(ex.code, problem.get("code", ""), problem.get("detail", ""), method, path, body) from None

    def _fake(self, method, path, body):
        """Risposta finta per la modalità a secco e per le scritture non eseguite."""
        n = next(self.counter)
        if method == "GET":
            base = path.split("?")[0]
            m = re.fullmatch(r"/elements/([^/]+)", base)
            if m:  # lo stato simulato segue i passaggi che lo script ha chiesto
                out = fixture("/elements/x")
                out["element"] = dict(out["element"], id=m.group(1), state=self.sim_state.get(m.group(1), ""))
                return out
            return fixture(base)
        m = re.fullmatch(r"/elements/([^/]+)/transitions", path)
        if m and isinstance(body, dict):
            self.sim_state[m.group(1)] = body.get("to", "")
        out = {"id": f"id-{n}", "key": f"SIM-{n}", "member_id": f"id-{n}", "state": "", "simulated": True,
               "element": {"id": f"id-{n}", "key": f"SIM-{n}", "state": ""}, "version": 1}
        if path.endswith("/project"):
            out["project"] = {"id": f"id-{n}", "key": f"SIM-{n}"}
        if isinstance(body, dict):
            out["title"] = body.get("title") or body.get("name") or ""
        return out

    def note(self, text):
        self.warnings.append(text)
        print("  ATTENZIONE", text, file=sys.stderr)


def quote(text):
    return urllib.parse.quote(text, safe="")


def strip_accents(text):
    import unicodedata
    return "".join(c for c in unicodedata.normalize("NFKD", text) if not unicodedata.combining(c))


def slugify(text):
    return re.sub(r"[^a-z0-9]+", ".", strip_accents(text).lower()).strip(".")


APPS_OFFLINE = [
    ("Gestione Sinistri", "CLAIMS"), ("Portale Clienti", "PORTALE"), ("App Agenti", "AGENTI"),
    ("Anagrafica e Polizze", "POLIZZE"), ("Pagamenti e Incassi", "PAGAM"), ("Data Warehouse", "DWH"),
    ("Identity e Accessi", "IAM"), ("Tariffazione Auto", "TARIFFE"),
]


def fixture(path):
    """Dati finti per la modalità offline: bastano a far percorrere allo script tutti i passi."""
    if path == "/me":
        return {"active_tenant": {"member_id": "id-admin", "tenant_id": "t-1", "modules": {}},
                "tenants": [{"slug": "assicurazioni-prova", "name": "Assicurazioni Prova SPA", "tenant_id": "t-1"}]}
    if path == "/admin/roles":
        keys = ["editor", "viewer", "requester", "architect", "portfolio_manager", "risk_manager", "incident_manager",
                "compliance_officer", "release_manager", "finance", "auditor"]
        return {"items": [{"id": f"role-{k}", "key": k, "name": k, "admin": False} for k in keys]}
    if path == "/admin/groups":
        return {"items": [{"id": f"grp-{i}", "name": n} for i, n in enumerate(
            ["Demand management", "PMO", "Compliance", "Risk management", "Incident management"])]}
    if path == "/admin/members":
        return {"items": [], "email_available": False, "me": "id-admin"}
    if path == "/architecture/applications":
        return {"items": [{"id": f"app-{i}", "key": f"ARC-{i}", "code": code, "name": name, "team_id": None}
                          for i, (name, code) in enumerate(APPS_OFFLINE, 1)]}
    if path == "/governance/bodies":
        return {"items": [{"id": "body-inv", "name": "Comitato investimenti", "kind": "investment_committee", "archived": False}]}
    if path == "/finance/overview":
        return {"fiscal_years": [{"id": "fy-1", "name": "Esercizio 2027", "status": "open"}],
                "categories": [{"id": f"cat-{c}", "code": c, "name": c} for c in ("SVIL", "CONS", "LIC", "CLOUD", "FORM")]}
    if path == "/grc/library":
        return {"frameworks": [], "starters": [{"key": k, "imported": False} for k in ("dora", "iso27001", "gdpr", "nis2")]}
    if path == "/regulations":
        return {"dora": True, "can_edit": True}
    if path == "/review-config":
        return {"types": [{"key": k} for k in ("security_review", "design_review", "preliminary_dpia", "compliance_opinion")]}
    if path.startswith("/elements/"):
        return {"element": {"id": "id-0", "key": "SIM-0", "state": ""}, "approvals": [], "transitions": [], "stakeholders": []}
    return {"items": []}
