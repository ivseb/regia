"""Entità e fornitori ICT, registro dei rischi e incidenti."""
from core import day, stamp
from ctx import eid, ekey, say, section
from people import app_key

RANK = ["Identificato", "Valutato", "In trattamento", "Monitorato", "In accettazione", "Accettato"]


def lei(n):
    """LEI di fantasia: 18 caratteri alfanumerici e 2 cifre finali (il prefisso 9999 non è assegnato a nessuno)."""
    return f"99990ASSIPROVA{n:04d}{n:02d}"


ENTITIES = [
    (1, "Assicurazioni Prova S.p.A.", "impresa di assicurazione", True, None),
    (2, "Prova Servizi Assicurativi S.r.l.", "intermediario assicurativo", False, 1),
]
CAPOGRUPPO = (9, "Gruppo Prova Holding S.A.")

PROVIDERS = [  # chiave, nome, ragione sociale, paese, tipo, sostituibilità, ruoli app, contratto
    ("cloud", "Nuvola Alpina", "Nuvola Alpina S.p.A.", "IT", "Infrastruttura cloud", "hard", ["portal", "claims"],
     dict(ref="AP-NA-2025-031", services="Calcolo, archiviazione e database gestiti per portale clienti e gestione sinistri", functions="Servizi digitali ai clienti",
          critical=True, criticality="critical", cost=42_000_000, end=420, notice=180)),
    ("appraisal", "Perizia Rapida Network", "Perizia Rapida Network S.r.l.", "IT", "Perizie e liquidazione", "medium", ["claims"],
     dict(ref="AP-PR-2024-012", services="Rete di periti per la valutazione dei danni Auto", functions="Liquidazione dei sinistri",
          critical=False, criticality="high", cost=18_500_000, end=250, notice=90)),
    ("gateway", "Varco Pagamenti", "Varco Pagamenti S.r.l.", "IT", "Gateway di pagamento", "medium", ["payments"],
     dict(ref="AP-VP-2023-007", services="Autorizzazione e regolamento dei pagamenti con carta", functions="Incassi dei premi",
          critical=True, criticality="critical", cost=12_000_000, end=55, notice=30)),
    ("soc", "Sentinella Rete", "Sentinella Rete S.r.l.", "IT", "Monitoraggio di sicurezza", "medium", ["iam"],
     dict(ref="AP-SR-2025-004", services="Centro operativo di sicurezza attivo ventiquattr'ore su ventiquattro", functions="Sicurezza degli accessi",
          critical=False, criticality="high", cost=9_600_000, end=300, notice=60)),
]

# chiave, titolo, categoria, (probabilità, impatto) inerente, residuo, trattamento, piano, scadenza trattamento, titolare, bersagli, fase da raggiungere
RISKS = [
    ("claims_down", "Indisponibilità prolungata della piattaforma sinistri", "Operativo", (3, 5), (2, 4), "mitigate",
     "Ambiente di ripristino in un secondo sito e prova di commutazione ogni trimestre.", 60, "risk", ["claims", "@cloud"], "Monitorato"),
    ("cloud_concentration", "Concentrazione su un unico fornitore cloud", "Terze parti", (3, 4), (2, 3), "accept", "", 0, "risk",
     ["portal", "@cloud"], "Accettato"),
    ("fraud", "Frodi nei sinistri non intercettate", "Frode", (4, 4), (3, 3), "mitigate",
     "Punteggio di sospetto frode su ogni denuncia e verifica a campione dei liquidatori.", 120, "dir_claims", ["claims"], "In trattamento"),
    ("dora_tlpt", "Test di resilienza non conformi alle richieste DORA", "Normativo", (3, 5), None, None, "", 0, "compliance", ["claims"], "Valutato"),
    ("privacy", "Violazione dei dati personali dei contraenti", "Privacy", (3, 5), (2, 4), "mitigate",
     "Cifratura dei campi sensibili e revisione trimestrale degli accessi.", 90, "ciso", ["policy", "dwh"], "In trattamento"),
    ("legacy_skill", "Perdita di competenze chiave sul core delle polizze", "Persone", (4, 3), None, None, "", 0, "lead_claims", ["policy"], "Valutato"),
    ("ransomware", "Attacco ransomware alle postazioni delle agenzie", "Sicurezza", (3, 4), None, None, "", 0, "ciso", [], "Identificato"),
    ("premium_error", "Errori nel calcolo del premio dopo l'aggiornamento tariffario", "Operativo", (2, 4), (1, 4), "accept", "", 0, "risk",
     ["pricing"], "In accettazione"),
]


def run_providers(ctx):
    section("Entità e fornitori ICT")
    api = ctx.api
    known = {e.get("lei"): e for e in ctx.items("/ict/entities")}
    for n, name, kind, holder, parent in ENTITIES:
        if lei(n) in known:
            continue
        body = {"lei": lei(n), "name": name, "country": "IT", "entity_type": kind, "competent_authority": "IVASS",
                "is_register_holder": holder, "included_on": "2025-01-17"}
        if parent:
            body.update({"parent_lei": lei(parent)})
        else:
            body.update({"parent_lei": lei(CAPOGRUPPO[0]), "parent_name": CAPOGRUPPO[1]})
        api.call("POST", "/ict/entities", body, soft=True)
    have = {p.get("name"): p for p in ctx.items("/ict/providers")}
    contracts = {c.get("reference") for c in ctx.items("/ict/contracts")}
    for key, name, legal, country, kind, subst, roles, c in PROVIDERS:
        prov = have.get(name)
        apps = [k for k in (app_key(ctx, r) for r in roles) if k]
        if prov is None:
            prov = api.call("POST", "/ict/providers", {
                "name": name, "legal_name": legal, "country": country, "provider_type": kind, "substitutability": subst,
                "owner_id": ctx.person("risk"), "applications": apps}, soft=True) or {}
            say(f"  fornitore {name}")
        ctx.providers[key] = {"key": prov.get("key", ""), "id": prov.get("id", "")}
        if c["ref"] in contracts or not prov.get("key"):
            continue
        api.call("POST", f"/ict/providers/{prov['key']}/contracts", {
            "reference": c["ref"], "service_type": kind, "services": c["services"], "functions": c["functions"],
            "supports_critical_function": c["critical"], "criticality": c["criticality"], "start_date": day(-400),
            "end_date": day(c["end"]), "notice_days": c["notice"], "annual_cost_cents": c["cost"], "currency": "EUR",
            "data_locations": ["IT"], "processing_locations": ["IT"],
            "exit_strategy": "Migrazione su un secondo fornitore entro nove mesi, con copie dei dati in formato aperto.",
            "exit_tested_on": day(-200), "governing_law": "italiana", "applications": apps,
            "entities": [lei(1), lei(2)]}, soft=True)


def run_risks(ctx):
    section("Rischi")
    api = ctx.api
    for key, title, category, inherent, residual, treatment, plan, due, owner, targets, goal in RISKS:
        found = ctx.lookup("risk", title)
        if found:
            ctx.risks[key] = {"id": found["id"], "key": found["key"]}
            rid = found["id"]
        else:
            bodies = []
            for t in targets:
                bodies.append((ctx.providers.get(t[1:]) or {}).get("key") if t.startswith("@") else app_key(ctx, t))
            body = {"title": title, "category": category, "inherent_likelihood": inherent[0], "inherent_impact": inherent[1],
                    "owner_id": ctx.person(owner), "targets": [b for b in bodies if b],
                    "description": "Rischio del registro di Assicurazioni Prova SPA (dati sintetici)."}
            made = api.call("POST", "/risks", body)
            ctx.remember("risk", title, made)
            rid, rkey = eid(made), ekey(made)
            ctx.risks[key] = {"id": rid, "key": rkey}
            say(f"  creato {rkey} · {title}")
        phase = ctx.state_of(rid) or RANK[0]
        if phase not in RANK:
            continue
        rk = RANK.index(phase)
        ref = ctx.risks[key]["key"] or rid
        if goal == "Identificato":
            continue
        if rk < 1:
            ctx.transition(rid, "Valutato", "Valutazione inerente completata")
        if goal == "Valutato":
            continue
        if goal == "Accettato" and rk < 4:
            api.call("PATCH", f"/risks/{ref}", {"residual_likelihood": residual[0], "residual_impact": residual[1], "treatment": "accept"}, soft=True)
            api.call("POST", f"/risks/{ref}/acceptance", {"until": day(365), "comment": "Strategia di uscita provata, costo della doppia infrastruttura non proporzionato."}, soft=True)
            ctx.decide(ref, comment="Accetto per un anno, poi rivalutiamo.")
            continue
        if goal == "In accettazione" and rk < 4:
            api.call("PATCH", f"/risks/{ref}", {"residual_likelihood": residual[0], "residual_impact": residual[1], "treatment": "accept"}, soft=True)
            api.call("POST", f"/risks/{ref}/acceptance", {"until": day(180), "comment": "Errore già coperto da un controllo di quadratura giornaliero."}, soft=True)
            continue
        if goal in ("In trattamento", "Monitorato") and rk < 2:
            api.call("PATCH", f"/risks/{ref}", {"treatment": treatment, "treatment_plan": plan, "treatment_due": day(due),
                                                "review_due": day(due + 90)}, soft=True)
            ctx.transition(rid, "In trattamento", "Piano di trattamento approvato")
        if goal == "Monitorato" and rk < 3:
            api.call("PATCH", f"/risks/{ref}", {"residual_likelihood": residual[0], "residual_impact": residual[1]}, soft=True)
            ctx.transition(rid, "Monitorato", "Misure attive, rischio residuo sotto controllo")


# ---------------------------------------------------------------------------------------------
INCIDENTS = [
    dict(key="cloud_outage", title="Portale sinistri non raggiungibile per un guasto del fornitore cloud", days=9, hours=4,
         description="Il portale e le API di denuncia hanno risposto con errori per oltre quattro ore: i clienti non hanno potuto aprire nuovi sinistri.",
         impacted=["portal", "claims"], clients=42000, pct=11.0, downtime=260, cost=1_800_000, cause="provider", provider="cloud",
         risk="claims_down", goal="Risolto", classify=True, postmortem=None),
    dict(key="slow_api", title="Rallentamento delle API di preventivazione", days=30, hours=1,
         description="I tempi di risposta del preventivatore sono saliti oltre i cinque secondi per un indice mancante dopo un rilascio.",
         impacted=["pricing"], clients=0, pct=0.0, downtime=25, cost=0, cause="system", provider=None, risk=None, goal="Chiuso",
         classify=False, postmortem=None),
    dict(key="phishing", title="Campagna di phishing verso le agenzie", days=3, hours=2,
         description="Tre agenzie hanno segnalato email che imitano il portale agenti; un operatore ha inserito le credenziali.",
         impacted=["agents", "iam"], clients=0, pct=0.0, downtime=0, cost=0, cause="cyber", provider=None, risk="ransomware",
         goal="In gestione", classify=False, postmortem=None),
    dict(key="premium_calc", title="Premi Casa calcolati con la tariffa sbagliata dopo il rilascio", days=21, hours=3,
         description="Per due giorni le nuove polizze Casa sono state emesse con un coefficiente tariffario superato.",
         impacted=["pricing", "policy"], clients=380, pct=0.1, downtime=0, cost=450_000, cause="process", provider=None, risk="premium_error",
         goal="Chiuso", classify=False,
         postmortem=dict(summary="Il coefficiente nuovo non era stato pubblicato nell'ambiente di produzione prima del rilascio del motore.",
                         root_cause="Mancava un controllo che confrontasse le tabelle tariffarie tra ambienti.",
                         lessons="Il controllo di coerenza delle tabelle entra nel gate di rilascio; le polizze emesse sono state ricalcolate.")),
]
PATH = ["Rilevato", "Classificato", "In gestione", "Risolto", "Postmortem", "Chiuso"]
PATH_SHORT = ["Rilevato", "Classificato", "In gestione", "Risolto", "Chiuso"]  # senza postmortem: solo gli incidenti non gravi


def run_incidents(ctx):
    section("Incidenti")
    api = ctx.api
    regulations = ctx.get("/regulations")
    dora_on = bool(regulations.get("dora"))
    if not dora_on and getattr(ctx.args, "enable_dora", False):
        dora_on = api.call("PUT", "/regulations", {"dora": True}, soft=True) is not None
    if not dora_on:
        api.note("la normativa DORA non è attiva: non classifico gli incidenti gravi. Attivala in Rischi e riesegui, oppure usa --enable-dora")
    for inc in INCIDENTS:
        found = ctx.lookup("incident", inc["title"])
        if found:
            iid, ikey = found["id"], found["key"]
        else:
            body = {"title": inc["title"], "description": inc["description"], "detected_at": stamp(-inc["days"], 8),
                    "clients_affected": inc["clients"], "clients_affected_pct": inc["pct"], "downtime_minutes": inc["downtime"],
                    "economic_impact_cents": inc["cost"], "cause": inc["cause"], "lead_id": ctx.person("incident"),
                    "impacted": [k for k in (app_key(ctx, r) for r in inc["impacted"]) if k]}
            prov = ctx.providers.get(inc["provider"] or "") or {}
            if prov.get("key"):
                body["cause_provider"] = prov["key"]
            made = api.call("POST", "/incidents", body)
            ctx.remember("incident", inc["title"], made)
            iid, ikey = eid(made), ekey(made)
            say(f"  creato {ikey} · {inc['title']}")
            if inc["risk"] and (ctx.risks.get(inc["risk"]) or {}).get("key"):
                api.call("POST", f"/incidents/{ikey}/links", {"target": ctx.risks[inc["risk"]]["key"]}, soft=True)
            api.call("POST", f"/incidents/{ikey}/events", {"kind": "communication", "at": stamp(-inc["days"], 9),
                                                           "text": "Avviso ai clienti e alle agenzie sui canali ufficiali."}, soft=True)
        # Anche un incidente creato in un giro precedente, quando DORA non era ancora attiva.
        if inc["classify"] and dora_on and not ctx.get(f"/incidents/{ikey}").get("classified_at"):
            api.call("POST", f"/incidents/{ikey}/classify", None, soft=True)
        state = ctx.state_of(iid) or PATH[0]
        path = PATH if inc["postmortem"] or inc["classify"] else PATH_SHORT
        if state in path:
            if inc["postmortem"] and path.index(state) < path.index("Postmortem"):
                api.call("PUT", f"/incidents/{ikey}/postmortem", inc["postmortem"], soft=True)
                ctx.advance(iid, path, "Postmortem", "Analisi completata")
            closing = "Servizio ripristinato, incidente chiuso senza impatto per i clienti" if inc["goal"] == "Chiuso" else ""
            ctx.advance(iid, path, inc["goal"], closing)
        if inc["key"] == "phishing":
            has_action = any(a for a in (ctx.get(f"/incidents/{ikey}").get("actions") or []))
            if not has_action:
                api.call("POST", f"/incidents/{ikey}/actions", {
                    "title": "Introdurre l'autenticazione a due fattori sul portale agenti", "assignee_id": ctx.person("ciso"), "due": day(30)}, soft=True)
    first_notification(ctx)


def first_notification(ctx):
    """Il primo passo della notifica DORA dell'incidente grave risulta inviato; gli altri restano da fare."""
    found = ctx.lookup("incident", INCIDENTS[0]["title"])
    if not found:
        return
    detail = ctx.get(f"/incidents/{found['key']}")
    for n in detail.get("notifications") or []:
        if n.get("scheme_key") == "dora" and n.get("stage_key") == "initial" and n.get("status") in ("pending", "draft"):
            ctx.api.call("POST", f"/regulatory-notifications/{n['id']}/submit", {
                "content": "Indisponibilità del servizio di denuncia sinistri online per circa quattro ore; circa l'11% dei clienti coinvolto; "
                           "causa individuata in un guasto del fornitore dell'infrastruttura cloud.",
                "reference": "PROVA-0001", "channel": "portale dell'autorità (fittizio)", "submitted_at": stamp(-9, 12)}, soft=True)
            say("  notifica iniziale registrata come inviata")

