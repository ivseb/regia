"""Contesto condiviso dai passi dello script: persone, team, applicazioni, ricerche e passaggi di stato."""
from core import Stop, quote


def eid(resp):
    """Identificativo dell'elemento in una risposta: alcune la danno piatta, altre dentro «element»."""
    if not isinstance(resp, dict):
        return ""
    return (resp.get("element") or {}).get("id") or resp.get("id") or ""


def ekey(resp):
    if not isinstance(resp, dict):
        return ""
    return (resp.get("element") or {}).get("key") or resp.get("key") or ""


def estate(resp):
    if not isinstance(resp, dict):
        return ""
    return (resp.get("element") or {}).get("state") or resp.get("state") or resp.get("phase") or ""


class Ctx:
    def __init__(self, api, args):
        self.api = api
        self.args = args
        self.admin_id = ""
        self.people = {}  # chiave interna -> id del membro
        self.units = {}  # nome -> id dell'unità organizzativa
        self.teams = {}  # nome -> {"id", "space"}
        self.apps = {}  # ruolo nella storia -> applicazione (dict con id, key, code, name)
        self.requests = {}  # chiave interna -> {"id", "key", ...}
        self.projects = {}  # chiave interna della richiesta -> {"id", "key"}
        self.changes = {}  # chiave interna -> {"id", "key"}
        self.risks = {}  # chiave interna -> {"id", "key"}
        self.providers = {}  # chiave interna -> {"key", "id"}
        self.controls = {}  # chiave interna -> {"key", "id"}
        self.releases = {}
        self._index = {}

    # -- lettura ------------------------------------------------------------------------------
    def get(self, path, soft=False):
        return self.api.call("GET", path, soft=soft) or {}

    def items(self, path):
        return self.get(path).get("items") or []

    def person(self, key):
        return self.people.get(key) or self.admin_id

    # -- ricerca per titolo (idempotenza) ------------------------------------------------------
    def lookup(self, type_key, title):
        """Elemento di quel tipo con quel titolo esatto, o None. L'elenco del tipo si legge una volta."""
        cache = self._index.get(type_key)
        if cache is None:
            cache = {}
            cursor = ""
            while True:
                path = f"/elements?q={quote('type:' + type_key)}&limit=200" + (f"&cursor={quote(cursor)}" if cursor else "")
                page, err = self.api.attempt("GET", path)
                if err is not None:
                    if err.status == 422:  # tipo non ancora nato nell'organizzazione: nessun elemento
                        break
                    raise Stop(str(err))
                for el in page.get("items") or []:
                    cache[el.get("title")] = el
                cursor = page.get("next") or ""
                if not cursor:
                    break
            self._index[type_key] = cache
        return cache.get(title)

    def remember(self, type_key, title, resp):
        self._index.setdefault(type_key, {})[title] = {"id": eid(resp), "key": ekey(resp), "title": title, "state": estate(resp)}

    # -- elementi, passaggi di stato, approvazioni ---------------------------------------------
    def element(self, ref):
        return self.get(f"/elements/{quote(ref)}")

    def state_of(self, ref):
        return estate(self.element(ref))

    def transition(self, el_id, to, comment=""):
        """Porta l'elemento nello stato `to`. Se un controllo lo impedisce, l'amministratore scavalca d'ufficio."""
        body = {"to": to, "comment": comment or ""}
        _, err = self.api.attempt("POST", f"/elements/{el_id}/transitions", body)
        if err is None:
            return True
        if err.code == "validation.transition_gate" or (err.status in (409, 422) and "gate" in err.code):
            body["override"] = True
            body["comment"] = comment or "Dati sintetici di prova"
            _, err = self.api.attempt("POST", f"/elements/{el_id}/transitions", body)
            if err is None:
                print(f"    passaggio a «{to}» forzato d'ufficio")
                return True
        self.api.note(f"{err} (passaggio a «{to}» non riuscito)")
        return False

    def advance(self, el_id, order, target, comment=""):
        """Percorre `order` (elenco degli stati in sequenza) da dove sta l'elemento fino a `target`."""
        if target not in order:
            raise Stop(f"Stato {target} fuori percorso")
        goal = order.index(target)
        current = self.state_of(el_id)
        if current and current not in order:
            self.api.note(f"{el_id} è in «{current}», fuori dal percorso previsto: non lo sposto")
            return current
        start = order.index(current) + 1 if current else 1
        for step in order[start:goal + 1]:
            if not self.transition(el_id, step, comment):
                break
            current = step
        return current

    def decide(self, ref, subject=None, comment="Approvato nei dati sintetici di prova", stop_at=None):
        """Decide d'ufficio i passi di approvazione in sospeso, nell'ordine. Con stop_at si ferma a quel passo."""
        for _ in range(8):
            detail = self.element(ref)
            pending = None
            for appr in detail.get("approvals") or []:
                if appr.get("status") != "pending" or (subject and appr.get("subject") != subject):
                    continue
                steps = [s for s in appr.get("steps") or [] if s.get("decision") == "pending"]
                if steps:
                    pending = min(steps, key=lambda s: s.get("ordinal", 0))
                    break
            if not pending:
                return "none"
            if stop_at and stop_at.lower() in str(pending.get("approver", "")).lower():
                return "stopped"
            _, err = self.api.attempt("POST", f"/approvals/steps/{pending['id']}/decision", {"decision": "approved", "comment": comment})
            if err is not None:
                self.api.note(f"{err} (approvazione di {ref})")
                return "error"
            if self.api.offline or not self.api.apply:
                return "simulated"
        return "many"


def say(text):
    print(text, flush=True)


def section(title):
    print(f"\n== {title}", flush=True)

