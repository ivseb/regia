"""Conformità: quadri normativi, controlli, evidenze, valutazioni di efficacia e una verifica interna."""
from core import day, stamp
from ctx import eid, ekey, say, section

STARTERS = ["dora", "iso27001"]

# titolo, testo, responsabile, frequenza, tipo, automazione, requisiti (quadro, riferimento), messo in esercizio
CONTROLS = [
    ("Gestione degli accessi privilegiati", "Gli account amministrativi sono nominali, approvati e registrati; le credenziali condivise sono vietate.",
     "ciso", "quarterly", "preventive", "semi", [("iso27001", "A.5.15"), ("iso27001", "A.8.2"), ("dora", "Art. 9")], True),
    ("Revisione periodica degli accessi alle applicazioni", "Ogni trimestre i responsabili confermano chi ha accesso alle applicazioni critiche.",
     "compliance", "quarterly", "detective", "manual", [("iso27001", "A.5.18")], True),
    ("Backup e ripristino dei dati dei sinistri", "Copie giornaliere cifrate e prova di ripristino mensile su un ambiente isolato.",
     "lead_platform", "monthly", "corrective", "semi", [("iso27001", "A.8.13"), ("dora", "Art. 12")], True),
    ("Registro e classificazione degli incidenti ICT", "Ogni incidente è registrato, classificato e, se grave, notificato all'autorità nei termini.",
     "incident", "continuous", "detective", "manual", [("dora", "Art. 17"), ("dora", "Art. 19")], True),
    ("Gestione dei fornitori ICT critici", "Registro dei contratti, valutazione del rischio del fornitore e strategia di uscita provata.",
     "risk", "annual", "preventive", "manual", [("dora", "Art. 28"), ("iso27001", "A.5.19"), ("iso27001", "A.5.21")], True),
    ("Test di resilienza operativa digitale", "Piano annuale dei test sui servizi critici con esiti documentati e azioni di rimedio.",
     "ciso", "annual", "detective", "manual", [("dora", "Art. 24"), ("dora", "Art. 25")], True),
    ("Gestione delle vulnerabilità tecniche", "Analisi continua delle applicazioni, scadenze di correzione per gravità e eccezioni approvate.",
     "ciso", "monthly", "detective", "automatic", [("iso27001", "A.8.8")], True),
    ("Controllo delle modifiche in produzione", "Ogni modifica passa dal comitato modifiche, ha un piano di ritorno e una verifica dopo il rilascio.",
     "release", "continuous", "preventive", "semi", [("iso27001", "A.8.32"), ("dora", "Art. 9")], True),
    ("Formazione sulla sicurezza per dipendenti e agenzie", "Corso annuale obbligatorio con prova finale e simulazioni di phishing.",
     "compliance", "annual", "preventive", "manual", [("iso27001", "A.6.3")], False),
    ("Tutela dei dati personali dei contraenti", "Registro dei trattamenti aggiornato e valutazione d'impatto per i trattamenti ad alto rischio.",
     "compliance", "annual", "preventive", "manual", [("iso27001", "A.5.34")], True),
]

# titolo del controllo -> (esito, nota)
ASSESSMENTS = {
    "Gestione degli accessi privilegiati": ("effective", ""),
    "Revisione periodica degli accessi alle applicazioni": ("partial", "Due applicazioni non hanno risposto alla revisione di settembre."),
    "Backup e ripristino dei dati dei sinistri": ("effective", ""),
    "Gestione dei fornitori ICT critici": ("partial", "La strategia di uscita del fornitore cloud non è stata provata nell'ultimo anno."),
    "Test di resilienza operativa digitale": ("ineffective", "Il piano dei test non copre ancora i servizi di pagamento."),
    "Controllo delle modifiche in produzione": ("effective", ""),
}

# titolo del controllo, titolo dell'evidenza, collettore, quando (giorni fa), scade tra (giorni; negativo = già scaduta)
EVIDENCE = [
    ("Gestione degli accessi privilegiati", "Estratto degli account amministrativi di dicembre", "access_review", 12, 80),
    ("Revisione periodica degli accessi alle applicazioni", "Esito della revisione accessi del terzo trimestre", "access_review", 80, 20),
    ("Backup e ripristino dei dati dei sinistri", "Verbale della prova di ripristino di novembre", "restore_test", 25, 60),
    ("Gestione delle vulnerabilità tecniche", "Rapporto mensile delle vulnerabilità aperte", "vuln_report", 8, 22),
    ("Controllo delle modifiche in produzione", "Registro dei change del mese", "change_log", 5, 25),
    ("Formazione sulla sicurezza per dipendenti e agenzie", "Attestati del corso dell'anno precedente", "training_records", 400, -35),
]


def pick(items, hint):
    """Primo punto valutabile del quadro che coincide con il riferimento o ne è un figlio."""
    exact = next((i for i in items if i.get("ref") == hint and i.get("assessable")), None)
    if exact:
        return exact["ref"]
    child = next((i for i in items if str(i.get("ref", "")).startswith(hint) and i.get("assessable")), None)
    return child["ref"] if child else None


def run_frameworks(ctx):
    section("Quadri normativi")
    library = ctx.get("/grc/library")
    imported = {s["key"]: s.get("imported") for s in library.get("starters") or []}
    ctx.frameworks = {}
    for key in STARTERS:
        if not imported.get(key) and key in imported:
            ctx.api.call("POST", f"/grc/starters/{key}", {"enable": True}, soft=True)
            say(f"  importato il quadro {key}")
        items = ctx.get(f"/grc/frameworks/{key}").get("items") or []
        ctx.frameworks[key] = items


def run_controls(ctx):
    section("Controlli")
    api = ctx.api
    listed = {c.get("title"): c for c in ctx.items("/grc/controls")}
    for title, text, owner, freq, kind, automation, wanted, operate in CONTROLS:
        control = listed.get(title)
        if control is None:
            reqs = []
            for fw, hint in wanted:
                ref = pick(ctx.frameworks.get(fw) or [], hint)
                if ref:
                    reqs.append({"ref": f"{fw}:{ref}", "coverage": "full", "note": ""})
            body = {"title": title, "text": text, "owner_id": ctx.person(owner), "frequency": freq, "kind": kind,
                    "automation": automation, "requirements": reqs}
            made = api.call("POST", "/grc/controls", body, soft=True)
            if not made:
                continue
            control = {"id": eid(made) or made.get("id"), "key": ekey(made) or made.get("key"), "phase": "Bozza", "effectiveness": "not_assessed"}
            say(f"  creato {control['key']} · {title} ({len(reqs)} requisiti)")
            if operate and reqs:
                ctx.transition(control["id"], "In esercizio", "Controllo operativo")
        ctx.controls[title] = {"id": control.get("id"), "key": control.get("key"), "effectiveness": control.get("effectiveness", "")}
    for title, (outcome, note) in ASSESSMENTS.items():
        c = ctx.controls.get(title)
        if c and c.get("key") and c.get("effectiveness") in ("", "not_assessed", None):
            body = {"effectiveness": outcome}
            if note:
                body["note"] = note
            api.call("POST", f"/grc/controls/{c['key']}/assessment", body, soft=True)


def run_evidence(ctx):
    section("Evidenze")
    api = ctx.api
    for control, title, collector, ago, valid in EVIDENCE:
        c = ctx.controls.get(control)
        if not c or not c.get("key"):
            continue
        api.call("POST", "/grc/evidence/automatic", {
            "collector": collector, "external_ref": f"synthetic-{collector}-{ago}", "title": title,
            "summary": "Documento raccolto per i dati sintetici di Assicurazioni Prova.", "controls": [c["key"]],
            "occurred_at": stamp(-ago, 9), "valid_until": day(valid)}, soft=True)
    existing = {e.get("title") for e in ctx.items("/grc/evidence")}
    notes = [("Dichiarazione del responsabile sul registro dei trattamenti", "Tutela dei dati personali dei contraenti", True),
             ("Bozza del piano dei test di resilienza", "Test di resilienza operativa digitale", False)]
    for title, control, validate in notes:
        c = ctx.controls.get(control)
        if not c or not c.get("key") or title in existing:
            continue
        made = api.call("POST", "/grc/evidence", {"controls": [c["key"]], "kind": "note", "title": title,
                                                   "note": "Dichiarazione sintetica di prova, nessun documento reale.",
                                                   "valid_from": day(-10), "valid_until": day(355)}, soft=True)
        if made and validate:
            api.call("POST", f"/grc/evidence/{ekey(made) or made.get('key')}/validate", {"note": "Verificata dal compliance officer"}, soft=True)


def run_audit(ctx):
    section("Verifica interna")
    api = ctx.api
    title = "Verifica interna di conformità DORA 2026"
    if any(e.get("title") == title for e in ctx.items("/grc/audit/engagements")):
        say("  esiste la verifica interna")
        return
    keys = [ctx.controls[t]["key"] for t in ("Gestione dei fornitori ICT critici", "Test di resilienza operativa digitale",
                                              "Registro e classificazione degli incidenti ICT", "Backup e ripristino dei dati dei sinistri")
            if t in ctx.controls and ctx.controls[t].get("key")]
    made = api.call("POST", "/grc/audit/engagements", {
        "title": title, "framework": "dora", "period_from": "2026-01-01", "period_to": "2026-12-31",
        "note": "Verifica annuale dell'audit interno sui controlli collegati agli articoli DORA.", "controls": keys}, soft=True)
    if not made or not keys:
        return
    engagement = made.get("id")
    api.call("POST", f"/grc/audit/engagements/{engagement}/requests", {
        "control": keys[0], "title": "Contratti con i fornitori ICT critici e strategie di uscita",
        "body": "Serve l'elenco aggiornato dei contratti, con le strategie di uscita e l'ultima prova.", "due": day(14),
        "assignee": ctx.person("risk")}, soft=True)
    finding = api.call("POST", f"/grc/audit/engagements/{engagement}/findings", {
        "control": keys[1], "severity": "high", "title": "Il piano dei test non copre i servizi di pagamento",
        "description": "I servizi di incasso online non risultano nel piano annuale dei test di resilienza."}, soft=True)
    if finding and finding.get("id"):
        api.call("POST", f"/grc/audit/findings/{finding['id']}/plan", {
            "action_plan": "Estendere il piano ai servizi di pagamento e completare il primo test entro il secondo trimestre.",
            "action_due": day(120)}, soft=True)

