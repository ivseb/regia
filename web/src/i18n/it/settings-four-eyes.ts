// «Quattro occhi» sulle modifiche sensibili (docs/four-eyes.md, pagine in pages/approvals/FourEyes.tsx).
// Le etichette del registro di audit (AuditLog.tsx) stanno in fondo.
import type { Source } from "../types";

export default {
  // Voci sensibili.
  "settings.quattroOcchi.kind.approval_policy": "Chi approva (un iter)",
  "settings.quattroOcchi.kind.approval_stage_policy": "Chi approva (un iter nuovo)",
  "settings.quattroOcchi.kind.risk_acceptance_policy": "Chi accetta i rischi",
  "settings.quattroOcchi.kind.risk_matrix": "Matrice dei rischi",
  "settings.quattroOcchi.kind.requirement_exception_policy": "Chi approva le deroghe ai requisiti",
  "settings.quattroOcchi.kind.vuln_exception_policy": "Chi approva le eccezioni sulle vulnerabilità",
  "settings.quattroOcchi.kind.gate_approvers": "Chi approva gli override del gate",
  "settings.quattroOcchi.kind.gate_policy": "Regole del gate di rilascio",
  "settings.quattroOcchi.kind.gate_policy_delete": "Gate di rilascio tolto",
  "settings.quattroOcchi.kind.gate_evidence_map": "Evidenze del gate di rilascio",
  "settings.quattroOcchi.kind.requirement_applicability": "Applicabilità di una norma",
  "settings.quattroOcchi.kind.control_applicability": "Applicabilità di un controllo",
  "settings.quattroOcchi.kind.process_publish": "Pubblicazione di un processo con approvazioni",
  "settings.quattroOcchi.area.processes": "Processi",
  "settings.quattroOcchi.area.reviews": "Valutazioni",
  "settings.quattroOcchi.area.requirements": "Requisiti",
  "settings.quattroOcchi.area.devsecops": "DevSecOps",
  "settings.quattroOcchi.area.approvals": "Chi approva",
  "settings.quattroOcchi.area.portal": "Portale",
  "settings.quattroOcchi.area.governance": "Governance",
  "settings.quattroOcchi.area.risk": "Rischi",
  "settings.quattroOcchi.area.grc": "Conformità",

  // Stati.
  "settings.quattroOcchi.status.pending": "In attesa di approvazione",
  "settings.quattroOcchi.status.approved": "Approvata: è in vigore",
  "settings.quattroOcchi.status.rejected": "Rifiutata",
  "settings.quattroOcchi.status.withdrawn": "Ritirata",
  "settings.quattroOcchi.status.superseded": "Superata: l'oggetto è cambiato",

  // Avvisi sulle pagine di configurazione.
  "settings.quattroOcchi.proposedNotice": "Modifica inviata: ora serve l'approvazione di un secondo responsabile.",
  "settings.quattroOcchi.banner": {
    one: "C'è una modifica in attesa di approvazione.",
    other: "Ci sono {count} modifiche in attesa di approvazione.",
  },
  "settings.quattroOcchi.banner.open": "Apri la proposta",
  "settings.quattroOcchi.banner.mine": "L'hai preparata tu.",

  // Pagina delle proposte.
  "settings.quattroOcchi.path": "Configurazione",
  "settings.quattroOcchi.title": "Modifiche da approvare",
  "settings.quattroOcchi.intro":
    "Alcune modifiche alla configurazione contano molto, come chi approva o le regole del rilascio. Chi le prepara non le pubblica da solo: le guarda un secondo responsabile. L'amministratore può pubblicare subito.",
  "settings.quattroOcchi.tab.todo": "Da approvare",
  "settings.quattroOcchi.tab.mine": "Preparate da me",
  "settings.quattroOcchi.tab.decided": "Già decise",
  "settings.quattroOcchi.empty.todo": "Nessuna modifica aspetta la tua approvazione.",
  "settings.quattroOcchi.empty.mine": "Non hai modifiche in attesa.",
  "settings.quattroOcchi.empty.decided": "Nessuna modifica decisa finora.",
  "settings.quattroOcchi.row.by": "Preparata da {name}",
  "settings.quattroOcchi.row.decidedBy": "{status} da {name}",
  "settings.quattroOcchi.row.open": "Apri",

  // Pagina di una proposta.
  "settings.quattroOcchi.back": "Tutte le modifiche",
  "settings.quattroOcchi.detail.what": "Cosa cambia",
  "settings.quattroOcchi.detail.noChanges": "Non ci sono differenze da mostrare.",
  "settings.quattroOcchi.detail.proposed": "Preparata da {name}, {when}.",
  "settings.quattroOcchi.detail.decided": "{status} da {name}, {when}.",
  "settings.quattroOcchi.detail.note": "Motivo: {note}",
  "settings.quattroOcchi.detail.stale":
    "L'oggetto è cambiato dopo che la modifica è stata preparata. Non si può approvare: va preparata di nuovo.",
  "settings.quattroOcchi.detail.mineHint":
    "L'hai preparata tu, quindi la deve approvare un altro responsabile. Puoi ritirarla.",
  "settings.quattroOcchi.detail.waitHint":
    "Non puoi approvarla. La può approvare un altro responsabile della stessa area o l'amministratore.",
  "settings.quattroOcchi.detail.object": "Che cosa",
  "settings.quattroOcchi.approve": "Approva e pubblica",
  "settings.quattroOcchi.approving": "Approvazione…",
  "settings.quattroOcchi.reject": "Rifiuta",
  "settings.quattroOcchi.reject.label": "Perché la rifiuti?",
  "settings.quattroOcchi.reject.hint": "Chi l'ha preparata leggerà questo motivo.",
  "settings.quattroOcchi.reject.confirm": "Conferma il rifiuto",
  "settings.quattroOcchi.reject.cancel": "Annulla",
  "settings.quattroOcchi.withdraw": "Ritira",
  "settings.quattroOcchi.withdraw.confirm": "Ritirare la modifica? Non verrà pubblicata.",
  "settings.quattroOcchi.done.approved": "Approvata: la modifica è in vigore.",

  // Elenco delle cose sensibili.
  "settings.quattroOcchi.settings.title": "Cosa passa dalla seconda approvazione",
  "settings.quattroOcchi.settings.intro":
    "Spunta le modifiche che chi non è amministratore deve far approvare da un secondo responsabile. Quelle senza spunta si pubblicano subito.",
  "settings.quattroOcchi.settings.adminOnly": "Solo l'amministratore dell'organizzazione può cambiare questo elenco.",
  "settings.quattroOcchi.settings.save": "Salva l'elenco",
  "settings.quattroOcchi.settings.saved": "Elenco salvato.",
  "settings.quattroOcchi.settings.reset": "Torna alle impostazioni predefinite",
  "settings.quattroOcchi.settings.default": "predefinita",

  // Nomi dei campi nelle differenze.
  "settings.quattroOcchi.field.mode": "Modalità",
  "settings.quattroOcchi.field.rules": "Regole",
  "settings.quattroOcchi.field.override_enabled": "Override consentiti",
  "settings.quattroOcchi.field.override_hours": "Ore di un override",
  "settings.quattroOcchi.field.name": "Nome",
  "settings.quattroOcchi.field.description": "Descrizione",
  "settings.quattroOcchi.field.default": "Predefinita",
  "settings.quattroOcchi.field.appetite_score": "Soglia di appetito",
  "settings.quattroOcchi.field.likelihood": "Livelli di probabilità",
  "settings.quattroOcchi.field.impact": "Livelli di impatto",
  "settings.quattroOcchi.field.bands": "Fasce",
  "settings.quattroOcchi.field.items": "Voci",
  "settings.quattroOcchi.field.approvers": "Chi approva",
  "settings.quattroOcchi.field.valid_days": "Giorni di validità",
  "settings.quattroOcchi.field.production_only": "Solo in produzione",

  // Frasi di «Cosa cambia».
  "settings.quattroOcchi.change.item_changed": "{field}: «{name}» cambia ({detail})",
  "settings.quattroOcchi.change.policy_created": "Nasce la politica di approvazione, finora non c'era.",
  "settings.quattroOcchi.change.matrix_created": "Nasce la matrice «{name}».",
  "settings.quattroOcchi.change.gate_policy_deleted":
    "Il gate dell'ambiente «{environment}» viene tolto: il rilascio passa senza regole.",
  "settings.quattroOcchi.change.decisions_replaced": "Le decisioni a mano passano da {before} a {after}.",
  "settings.quattroOcchi.change.decision.applicable": "Si applica a {target}.",
  "settings.quattroOcchi.change.decision.not_applicable": "Non si applica a {target}.",
  "settings.quattroOcchi.change.decision.under_review": "Da valutare per {target}.",
  "settings.quattroOcchi.change.decision_removed":
    "Per {target} si toglie la decisione a mano: torna a valere la regola.",
  "settings.quattroOcchi.change.whole": "tutta l'organizzazione",
  "settings.quattroOcchi.change.justification": "Motivazione: «{text}»",
  "settings.quattroOcchi.change.process_publish":
    "Si pubblica la versione {version} del processo (ora in vigore: {in_force}).",
  "settings.quattroOcchi.change.process_approval": "Passo con approvazione verso «{to}»: {approval}.",

  // Avvisi.
  "settings.quattroOcchi.notif.label": "Modifiche alla configurazione",
  "settings.quattroOcchi.notif.hint": "Quando una modifica aspetta la tua approvazione o ne è stata decisa una tua.",
  "settings.quattroOcchi.notif.proposed":
    "<b>{by}</b> ha preparato una modifica a «{title}» e aspetta la tua approvazione",
  "settings.quattroOcchi.notif.approved": "{by} ha approvato la tua modifica a «{title}»: ora è in vigore",
  "settings.quattroOcchi.notif.rejected": "{by} ha rifiutato la tua modifica a «{title}»: {note}",
  "settings.quattroOcchi.notif.superseded":
    "La tua modifica a «{title}» non vale più: l'oggetto è cambiato. Va rifatta",
  "settings.quattroOcchi.notif.withdrawn": "{by} ha ritirato la modifica a «{title}»",
  "settings.quattroOcchi.notif.plain": "Modifica alla configurazione: «{title}»",

  // «Da fare».
  "settings.quattroOcchi.todo.title": "Modifiche da approvare",
  "settings.quattroOcchi.todo.hint":
    "Un collega ha preparato queste modifiche alla configurazione. Guarda cosa cambia e decidi.",
  "settings.quattroOcchi.todo.open": "Guarda e decidi",

  // Registro di audit.
  "settings.audit.action.config.proposal.create": "Modifica sensibile preparata",
  "settings.audit.action.config.proposal.approve": "Modifica sensibile approvata da un secondo responsabile",
  "settings.audit.action.config.proposal.reject": "Modifica sensibile rifiutata",
  "settings.audit.action.config.proposal.withdraw": "Modifica sensibile ritirata",
  "settings.audit.action.config.proposal.superseded": "Modifica sensibile superata",
  "settings.audit.action.config.change.skipped": "Modifica sensibile pubblicata senza seconda approvazione",
  "settings.audit.action.config.sensitive.update": "Elenco delle modifiche sensibili cambiato",
} satisfies Source;
