"""Contesto condiviso dai passi dello script: persone, team, applicazioni, ricerche e passaggi di stato."""
from core import Stop, quote


# Nomi di fase dei processi di partenza e significato che il motore ne ricava (internal/engine/core/meaning.go).
# Un processo personalizzato rinomina le fasi ma ne dichiara il significato: lo script scrive i nomi di
# partenza e li traduce, fase per fase, nel processo dell'elemento.
MEANING_OF = {
    "bozza": "draft", "inviata": "submitted", "triage": "taken_on", "valutazione": "assessment",
    "stima di massima": "assessment", "prioritizzazione": "priority", "approvazione": "approval",
    "pianificazione": "approved", "in esecuzione": "execution", "in pianificazione": "planning",
    "in chiusura": "closure", "accettato": "accepted",
}


def phase_meaning(phase):
    return phase.get("meaning") or MEANING_OF.get((phase.get("name") or "").lower(), "")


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

    def phases(self, el_id, order):
        """Traduce i nomi di partenza in `order` nelle fasi del processo dell'elemento: prima per nome, poi
        per significato («Approvazione» diventa la fase che dichiara «approval»); None dove il processo non
        ha quella fase. Senza fasi nella risposta (prova a secco) i nomi restano quelli."""
        phases = self.element(el_id).get("phases") or []
        if not phases:
            return list(order)
        names = {p.get("name") for p in phases}
        by_meaning, done = {}, None
        for p in phases:
            if p.get("off_path"):
                continue
            if phase_meaning(p):
                by_meaning.setdefault(phase_meaning(p), p["name"])
            if p.get("category") == "done" and done is None:
                done = p["name"]
        out = []
        for n in order:
            if n in names:
                out.append(n)
            elif MEANING_OF.get(n.lower()) in by_meaning:
                out.append(by_meaning[MEANING_OF[n.lower()]])
            elif n == order[-1] and n.lower() in ("chiusa", "chiuso", "fatto") and done:
                out.append(done)
            else:
                out.append(None)
        return out

    def meaning(self, el_id):
        """Significato della fase in cui sta l'elemento («done» per una fase conclusa senza significato)."""
        detail = self.element(el_id)
        state = estate(detail)
        for p in detail.get("phases") or []:
            if p.get("name") == state:
                return phase_meaning(p) or ("done" if p.get("category") == "done" else "")
        return MEANING_OF.get(state.lower(), "")

    def advance(self, el_id, order, target, comment=""):
        """Percorre `order` (gli stati in sequenza, con i nomi di partenza) da dove sta l'elemento fino a
        `target`. I passi che il processo dell'elemento non ha si saltano; se manca la meta, ci si ferma
        all'ultima fase che c'è prima di lei."""
        if target not in order:
            raise Stop(f"Stato {target} fuori percorso")
        mapped = self.phases(el_id, order)
        path = []
        for m in mapped:
            if m and m not in path:
                path.append(m)
        goal = next((m for m in reversed(mapped[:order.index(target) + 1]) if m), None)
        current = self.state_of(el_id)
        if goal is None:
            return current
        if current and current not in path:
            self.api.note(f"{el_id} è in «{current}», fuori dal percorso previsto: non lo sposto")
            return current
        start = path.index(current) + 1 if current else 1
        for step in path[start:path.index(goal) + 1]:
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

