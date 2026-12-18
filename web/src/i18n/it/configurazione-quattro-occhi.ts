// «Quattro occhi» sulle modifiche sensibili (docs/quattro-occhi.md, pagine in pages/QuattroOcchi.tsx).
// Le etichette del registro di audit (AuditLog.tsx) stanno in fondo.
import type { Source } from "../types";

export default {
  // Voci sensibili.
  "configurazione.quattroOcchi.kind.approval_policy": "Chi approva (un iter)",
  "configurazione.quattroOcchi.kind.approval_stage_policy": "Chi approva (un iter nuovo)",
  "configurazione.quattroOcchi.kind.risk_acceptance_policy": "Chi accetta i rischi",
  "configurazione.quattroOcchi.kind.risk_matrix": "Matrice dei rischi",
  "configurazione.quattroOcchi.kind.requirement_exception_policy": "Chi approva le deroghe ai requisiti",
  "configurazione.quattroOcchi.kind.vuln_exception_policy": "Chi approva le eccezioni sulle vulnerabilità",
  "configurazione.quattroOcchi.kind.gate_approvers": "Chi approva gli override del gate",
  "configurazione.quattroOcchi.kind.gate_policy": "Regole del gate di rilascio",
  "configurazione.quattroOcchi.kind.gate_policy_delete": "Gate di rilascio tolto",
  "configurazione.quattroOcchi.kind.gate_evidence_map": "Evidenze del gate di rilascio",
  "configurazione.quattroOcchi.kind.requirement_applicability": "Applicabilità di una norma",
  "configurazione.quattroOcchi.kind.control_applicability": "Applicabilità di un controllo",
  "configurazione.quattroOcchi.kind.process_publish": "Pubblicazione di un processo con approvazioni",
  "configurazione.quattroOcchi.area.processes": "Processi",
  "configurazione.quattroOcchi.area.reviews": "Valutazioni",
  "configurazione.quattroOcchi.area.requirements": "Requisiti",
  "configurazione.quattroOcchi.area.devsecops": "DevSecOps",
  "configurazione.quattroOcchi.area.approvals": "Chi approva",
  "configurazione.quattroOcchi.area.portal": "Portale",
  "configurazione.quattroOcchi.area.governance": "Governance",
  "configurazione.quattroOcchi.area.risk": "Rischi",
  "configurazione.quattroOcchi.area.grc": "Conformità",

  // Stati.
  "configurazione.quattroOcchi.status.pending": "In attesa di approvazione",
  "configurazione.quattroOcchi.status.approved": "Approvata: è in vigore",
  "configurazione.quattroOcchi.status.rejected": "Rifiutata",
  "configurazione.quattroOcchi.status.withdrawn": "Ritirata",
  "configurazione.quattroOcchi.status.superseded": "Superata: l'oggetto è cambiato",

  // Avvisi sulle pagine di configurazione.
  "configurazione.quattroOcchi.proposedNotice":
    "Modifica inviata: ora serve l'approvazione di un secondo responsabile.",
  "configurazione.quattroOcchi.banner": {
    one: "C'è una modifica in attesa di approvazione.",
    other: "Ci sono {count} modifiche in attesa di approvazione.",
  },
  "configurazione.quattroOcchi.banner.open": "Apri la proposta",
  "configurazione.quattroOcchi.banner.mine": "L'hai preparata tu.",

  // Pagina delle proposte.
  "configurazione.quattroOcchi.path": "Configurazione",
  "configurazione.quattroOcchi.title": "Modifiche da approvare",
  "configurazione.quattroOcchi.intro":
    "Alcune modifiche alla configurazione contano molto, come chi approva o le regole del rilascio. Chi le prepara non le pubblica da solo: le guarda un secondo responsabile. L'amministratore può pubblicare subito.",
  "configurazione.quattroOcchi.tab.todo": "Da approvare",
  "configurazione.quattroOcchi.tab.mine": "Preparate da me",
  "configurazione.quattroOcchi.tab.decided": "Già decise",
  "configurazione.quattroOcchi.empty.todo": "Nessuna modifica aspetta la tua approvazione.",
  "configurazione.quattroOcchi.empty.mine": "Non hai modifiche in attesa.",
  "configurazione.quattroOcchi.empty.decided": "Nessuna modifica decisa finora.",
  "configurazione.quattroOcchi.row.by": "Preparata da {name}",
  "configurazione.quattroOcchi.row.decidedBy": "{status} da {name}",
  "configurazione.quattroOcchi.row.open": "Apri",

  // Pagina di una proposta.
  "configurazione.quattroOcchi.back": "Tutte le modifiche",
  "configurazione.quattroOcchi.detail.what": "Cosa cambia",
  "configurazione.quattroOcchi.detail.noChanges": "Non ci sono differenze da mostrare.",
  "configurazione.quattroOcchi.detail.proposed": "Preparata da {name}, {when}.",
  "configurazione.quattroOcchi.detail.decided": "{status} da {name}, {when}.",
  "configurazione.quattroOcchi.detail.note": "Motivo: {note}",
  "configurazione.quattroOcchi.detail.stale":
    "L'oggetto è cambiato dopo che la modifica è stata preparata. Non si può approvare: va preparata di nuovo.",
  "configurazione.quattroOcchi.detail.mineHint":
    "L'hai preparata tu, quindi la deve approvare un altro responsabile. Puoi ritirarla.",
  "configurazione.quattroOcchi.detail.waitHint":
    "Non puoi approvarla. La può approvare un altro responsabile della stessa area o l'amministratore.",
  "configurazione.quattroOcchi.detail.object": "Che cosa",
  "configurazione.quattroOcchi.approve": "Approva e pubblica",
  "configurazione.quattroOcchi.approving": "Approvazione…",
  "configurazione.quattroOcchi.reject": "Rifiuta",
  "configurazione.quattroOcchi.reject.label": "Perché la rifiuti?",
  "configurazione.quattroOcchi.reject.hint": "Chi l'ha preparata leggerà questo motivo.",
  "configurazione.quattroOcchi.reject.confirm": "Conferma il rifiuto",
  "configurazione.quattroOcchi.reject.cancel": "Annulla",
  "configurazione.quattroOcchi.withdraw": "Ritira",
  "configurazione.quattroOcchi.withdraw.confirm": "Ritirare la modifica? Non verrà pubblicata.",
  "configurazione.quattroOcchi.done.approved": "Approvata: la modifica è in vigore.",

  // Elenco delle cose sensibili.
  "configurazione.quattroOcchi.settings.title": "Cosa passa dalla seconda approvazione",
  "configurazione.quattroOcchi.settings.intro":
    "Spunta le modifiche che chi non è amministratore deve far approvare da un secondo responsabile. Quelle senza spunta si pubblicano subito.",
  "configurazione.quattroOcchi.settings.adminOnly":
    "Solo l'amministratore dell'organizzazione può cambiare questo elenco.",
  "configurazione.quattroOcchi.settings.save": "Salva l'elenco",
  "configurazione.quattroOcchi.settings.saved": "Elenco salvato.",
  "configurazione.quattroOcchi.settings.reset": "Torna alle impostazioni predefinite",
  "configurazione.quattroOcchi.settings.default": "predefinita",

  // Nomi dei campi nelle differenze.
  "configurazione.quattroOcchi.field.mode": "Modalità",
  "configurazione.quattroOcchi.field.rules": "Regole",
  "configurazione.quattroOcchi.field.override_enabled": "Override consentiti",
  "configurazione.quattroOcchi.field.override_hours": "Ore di un override",
  "configurazione.quattroOcchi.field.name": "Nome",
  "configurazione.quattroOcchi.field.description": "Descrizione",
  "configurazione.quattroOcchi.field.default": "Predefinita",
  "configurazione.quattroOcchi.field.appetite_score": "Soglia di appetito",
  "configurazione.quattroOcchi.field.likelihood": "Livelli di probabilità",
  "configurazione.quattroOcchi.field.impact": "Livelli di impatto",
  "configurazione.quattroOcchi.field.bands": "Fasce",
  "configurazione.quattroOcchi.field.items": "Voci",
  "configurazione.quattroOcchi.field.approvers": "Chi approva",
  "configurazione.quattroOcchi.field.valid_days": "Giorni di validità",
  "configurazione.quattroOcchi.field.production_only": "Solo in produzione",

  // Frasi di «Cosa cambia».
  "configurazione.quattroOcchi.change.item_changed": "{field}: «{name}» cambia ({detail})",
  "configurazione.quattroOcchi.change.policy_created": "Nasce la politica di approvazione, finora non c'era.",
  "configurazione.quattroOcchi.change.matrix_created": "Nasce la matrice «{name}».",
  "configurazione.quattroOcchi.change.gate_policy_deleted":
    "Il gate dell'ambiente «{environment}» viene tolto: il rilascio passa senza regole.",
  "configurazione.quattroOcchi.change.decisions_replaced": "Le decisioni a mano passano da {before} a {after}.",
  "configurazione.quattroOcchi.change.decision.applicable": "Si applica a {target}.",
  "configurazione.quattroOcchi.change.decision.not_applicable": "Non si applica a {target}.",
  "configurazione.quattroOcchi.change.decision.under_review": "Da valutare per {target}.",
  "configurazione.quattroOcchi.change.decision_removed":
    "Per {target} si toglie la decisione a mano: torna a valere la regola.",
  "configurazione.quattroOcchi.change.whole": "tutta l'organizzazione",
  "configurazione.quattroOcchi.change.justification": "Motivazione: «{text}»",
  "configurazione.quattroOcchi.change.process_publish":
    "Si pubblica la versione {version} del processo (ora in vigore: {in_force}).",
  "configurazione.quattroOcchi.change.process_approval": "Passo con approvazione verso «{to}»: {approval}.",

  // Avvisi.
  "configurazione.quattroOcchi.notif.label": "Modifiche alla configurazione",
  "configurazione.quattroOcchi.notif.hint":
    "Quando una modifica aspetta la tua approvazione o ne è stata decisa una tua.",
  "configurazione.quattroOcchi.notif.proposed":
    "<b>{by}</b> ha preparato una modifica a «{title}» e aspetta la tua approvazione",
  "configurazione.quattroOcchi.notif.approved": "{by} ha approvato la tua modifica a «{title}»: ora è in vigore",
  "configurazione.quattroOcchi.notif.rejected": "{by} ha rifiutato la tua modifica a «{title}»: {note}",
  "configurazione.quattroOcchi.notif.superseded":
    "La tua modifica a «{title}» non vale più: l'oggetto è cambiato. Va rifatta",
  "configurazione.quattroOcchi.notif.withdrawn": "{by} ha ritirato la modifica a «{title}»",
  "configurazione.quattroOcchi.notif.plain": "Modifica alla configurazione: «{title}»",

  // «Da fare».
  "configurazione.quattroOcchi.todo.title": "Modifiche da approvare",
  "configurazione.quattroOcchi.todo.hint":
    "Un collega ha preparato queste modifiche alla configurazione. Guarda cosa cambia e decidi.",
  "configurazione.quattroOcchi.todo.open": "Guarda e decidi",

  // Registro di audit.
  "configurazione.audit.action.config.proposal.create": "Modifica sensibile preparata",
  "configurazione.audit.action.config.proposal.approve": "Modifica sensibile approvata da un secondo responsabile",
  "configurazione.audit.action.config.proposal.reject": "Modifica sensibile rifiutata",
  "configurazione.audit.action.config.proposal.withdraw": "Modifica sensibile ritirata",
  "configurazione.audit.action.config.proposal.superseded": "Modifica sensibile superata",
  "configurazione.audit.action.config.change.skipped": "Modifica sensibile pubblicata senza seconda approvazione",
  "configurazione.audit.action.config.sensitive.update": "Elenco delle modifiche sensibili cambiato",
} satisfies Source;
