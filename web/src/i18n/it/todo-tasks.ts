// Testi dei gruppi di chiavi «todo.hints.», «todo.postpone.», «todo.tasks.», «todo.mustKnow.», «todo.jumpTo.».
import type { Source } from "../types";

export default {
  // «Da fare»
  "todo.hints.youAre": "Sei: {roles}",
  "todo.hints.show": "mostra",
  "todo.hints.hide": "Nascondi",
  "todo.hints.separateLogins": "È una sezione a parte: non è compresa nel conteggio «cose aspettano te» in alto.",
  "todo.hints.esito.approve": "Approva: se tutti approvano, la richiesta passa in «{phase}».",
  "todo.hints.esito.approveStay": "Approva: la richiesta resta nella fase in cui è.",
  "todo.hints.esito.conditions":
    "Con condizioni: la richiesta passa in «{phase}» e le condizioni restano da soddisfare.",
  "todo.hints.esito.defer": "Rinvia: la richiesta torna in «{phase}» e chi la segue riceve la tua motivazione.",
  "todo.hints.esito.deferStay":
    "Rinvia: la richiesta resta nella fase in cui è e chi la segue riceve la tua motivazione.",
  "todo.hints.esito.reject": "Respingi: la richiesta passa in «{phase}» e chi la segue riceve la tua motivazione.",
  "todo.hints.esito.rejectStay":
    "Respingi: la richiesta resta nella fase in cui è e chi la segue riceve la tua motivazione.",
  "todo.postpone.approvazione":
    "«Rinvia» non decide: la richiesta resta dov'è o torna nella fase prevista dall'iter, e chi la segue riceve la tua motivazione. «Respingi» invece la chiude: non si farà.",
  "todo.postpone.altro":
    "«Rinvia» non è un no: torna a chi l'ha chiesta con la tua motivazione, e potrà essere chiesta di nuovo. «Respingi» dice di no a questa approvazione.",
  "todo.postpone.deroga":
    "«Rinvia» non è un no: la deroga torna a chi l'ha chiesta con la tua motivazione. «Respingi» la nega: il requisito resta da realizzare.",
  "todo.tasks.kind.project_step": "Il progetto aspetta te per andare avanti",
  "todo.tasks.kind.return_decide": "Il progetto dice che così non si può: decidi come si prosegue",
  "todo.tasks.kind.close_decide": "Chi guida il progetto propone di chiuderlo: decidi tu",
  "todo.tasks.return.decide": "Apri e decidi",
  "todo.tasks.kind.project_cancelled": "Il progetto è stato annullato: decidi che fare della richiesta",
  "todo.tasks.cancelled.decide": "Apri la richiesta e decidi",
  "todo.tasks.kind.question_answer": "Ti hanno chiesto di rispondere",
  "todo.tasks.questions.answer": "Apri e rispondi",
  "todo.tasks.kind.estimate_verify": "Verifica la stima",
  "todo.tasks.kind.estimate_decide": "Hanno proposto un'altra stima: decidi",
  "todo.tasks.estimate.verify": "Apri e verifica",
  "todo.tasks.estimate.first": "Prima {who} guarda la stima: su quella si scrive il budget.",
  "todo.tasks.estimate.decide": "Apri e decidi",

  // «Per Regia sei»: chi siede in un organo.
  "todo.tasks.ruolo.committee.chair": "Presidente di «{body}»",
  "todo.tasks.ruolo.committee.secretary": "Segretario di «{body}»",
  "todo.tasks.ruolo.committee.member": "Membro di «{body}»",
  "todo.tasks.ruolo.committee.next.chair":
    "Convoca le sedute, decidi i punti all'ordine del giorno e approva il verbale.",
  "todo.tasks.ruolo.committee.next.secretary":
    "Prepara l'ordine del giorno, convoca, registra le decisioni e scrivi il verbale.",
  "todo.tasks.ruolo.committee.next.member": "Partecipa alle sedute e decidi i punti all'ordine del giorno.",
  "todo.tasks.ruolo.committee.link": "Apri le sedute",

  // «Per Regia sei»: ruoli specialistici.
  "todo.tasks.ruolo.risk.name": "Risk manager",
  "todo.tasks.ruolo.risk.next": "Valuta i rischi appena segnalati e segui i trattamenti.",
  "todo.tasks.ruolo.risk.link": "Apri il registro dei rischi",
  "todo.tasks.ruolo.compliance.name": "Compliance officer",
  "todo.tasks.ruolo.compliance.next":
    "Tieni sotto controllo i controlli del perimetro: valida le evidenze e segui le richieste dell'auditor e le loro scadenze.",
  "todo.tasks.ruolo.compliance.link": "Apri la conformità",
  "todo.tasks.ruolo.dpo.name": "DPO",
  "todo.tasks.ruolo.dpo.next":
    "Tieni aggiornato il registro dei trattamenti e le DPIA, e notifica le violazioni dei dati entro 72 ore.",
  "todo.tasks.ruolo.dpo.link": "Apri la privacy",
  "todo.tasks.ruolo.auditor.name": "Auditor",
  "todo.tasks.ruolo.auditor.next":
    "Apri un incarico, estrai i campioni, chiedi le evidenze ai responsabili e registra i rilievi.",
  "todo.tasks.ruolo.auditor.link": "Apri lo spazio dell'auditor",
  "todo.tasks.ruolo.architect.name": "Architetto",
  "todo.tasks.ruolo.architect.next":
    "Tieni aggiornate applicazioni e asset e guarda gli impatti delle richieste sulle applicazioni.",
  "todo.tasks.ruolo.architect.link": "Apri l'architettura",
  "todo.tasks.ruolo.tester.name": "Tester",
  "todo.tasks.ruolo.tester.next": "Esegui i casi di test che ti assegnano.",
  "todo.tasks.ruolo.tester.link": "Apri i test",
  "todo.tasks.ruolo.continuity.name": "Continuità operativa",
  "todo.tasks.ruolo.continuity.next": "Tieni aggiornate le BIA e i piani di continuità e organizza le prove.",
  "todo.tasks.ruolo.continuity.link": "Apri la continuità",
  "todo.tasks.ruolo.security.name": "Sicurezza operativa",
  "todo.tasks.ruolo.security.next":
    "Segui le vulnerabilità assegnate a te e quelle scadute dei team, approva le azioni consentite nel CI e segnala i rischi che vedi.",
  "todo.tasks.ruolo.security.link": "Apri le vulnerabilità",
  "todo.tasks.ruolo.incident.name": "Incident manager",
  "todo.tasks.ruolo.incident.next": "Classifica gli incidenti e rispetta le scadenze delle notifiche alle autorità.",
  "todo.tasks.ruolo.incident.link": "Apri gli incidenti",
  "todo.tasks.ruolo.knowledge.name": "Revisore dei documenti",
  "todo.tasks.ruolo.knowledge.next": "Rivedi e approva i documenti che ti assegnano.",
  "todo.tasks.ruolo.knowledge.link": "Apri i documenti",

  // Sezioni nuove di «Da fare».
  "todo.tasks.sec.meetings": "Sedute",
  "todo.tasks.hint.meetings":
    "Le sedute dei comitati di cui sei presidente o segretario: ordine del giorno da preparare, convocazione, seduta da registrare, verbale da scrivere o da approvare.",
  "todo.tasks.sec.risks": "Rischi da valutare o da trattare",
  "todo.tasks.hint.risks":
    "Rischi appena segnalati da valutare, e rischi di cui sei titolare con il trattamento da scegliere, scaduto o da rivedere.",
  "todo.tasks.sec.auditWatch": "Richieste dell'auditor in corso",
  "todo.tasks.hint.auditWatch":
    "In sola lettura: le richieste dell'auditor aperte sui controlli del perimetro, rivolte ai responsabili, con le scadenze.",

  "todo.tasks.kind.update_asked": "Ti hanno chiesto un aggiornamento dello status report",
  "todo.tasks.update.write": "Scrivi lo status report",
  "todo.tasks.kind.project_setup": "Approvata: il progetto è da impostare",
  "todo.tasks.kind.project_follow": "Approvata: avanza con il progetto",
  "todo.tasks.kind.risk_assess": "Rischio da valutare",
  "todo.tasks.kind.risk_treat": "Trattamento da scegliere",
  "todo.tasks.kind.risk_treatment_late": "Trattamento scaduto",
  "todo.tasks.kind.risk_review": "Rischio da rivedere",
  "todo.tasks.kind.meeting_agenda": "Ordine del giorno da preparare",
  "todo.tasks.kind.meeting_convene": "Seduta da convocare",
  "todo.tasks.kind.meeting_record": "Seduta da registrare",
  "todo.tasks.kind.meeting_minutes": "Verbale da scrivere",
  "todo.tasks.kind.meeting_approve": "Verbale da approvare",
  "todo.tasks.kind.audit_watch": "Richiesta dell'auditor",

  "todo.tasks.setup.context": "Progetto {key} · {title}",
  "todo.tasks.setup.go": "Imposta il progetto {key}",
  "todo.tasks.setup.openRequest": "Apri la richiesta",
  "todo.tasks.follow.go": "Avanza con il progetto {key}",

  "todo.tasks.risk.reportedBy": "Segnalato da {name}",
  "todo.tasks.risk.assess": "Valuta il rischio",
  "todo.tasks.risk.treat": "Scegli il trattamento",
  "todo.tasks.risk.treatmentLate": "Aggiorna il trattamento",
  "todo.tasks.risk.review": "Rivedi il rischio",

  "todo.tasks.meeting.when": "Seduta del {date}",
  "todo.tasks.meeting.agenda": "Prepara l'ordine del giorno",
  "todo.tasks.meeting.convene": "Convoca la seduta",
  "todo.tasks.meeting.record": "Registra la seduta",
  "todo.tasks.meeting.minutes": "Scrivi il verbale",
  "todo.tasks.meeting.approve": "Approva il verbale",

  "todo.tasks.audit.to": "Rivolta a {name}",
  "todo.tasks.audit.open": "Apri il controllo",

  // Conferme con il link a dove si continua.
  "todo.tasks.done.epic": "È nato l'epic {key} sulla board {board}.",
  "todo.tasks.done.addStories": "Aggiungi le story",
  "todo.tasks.done.open": "Apri {key}",

  // Che cosa si decide.
  "todo.tasks.decision.budget": "Approvazione del budget {year} (v{version})",
  "todo.tasks.decision.budgetPlain": "Approvazione del budget",
  "todo.tasks.decision.transfer": "Approvazione di uno spostamento di budget",
  "todo.tasks.decision.campaign": "Approvazione di tutte le richieste di una campagna",
  "todo.tasks.decision.change": "Approvazione di una change request",
  "todo.tasks.decision.request": "Approvazione della richiesta",
  "todo.mustKnow": "Da sapere",
  "todo.mustKnow.critiche": { one: "una vulnerabilità critica", other: "{count} vulnerabilità critiche" },
  "todo.jumpTo.decisions": "Decisioni",
  "todo.jumpTo.reviews": "Valutazioni",
  "todo.jumpTo.verify": "Verifiche",
  "todo.jumpTo.impacts": "Impatti",
  "todo.jumpTo.time": "Timesheet e report",
  "todo.jumpTo.reports": "Report",
  "todo.jumpTo.mentions": "Menzioni",
  "todo.jumpTo.config": "Modifiche",
  "todo.jumpTo.requests": "Richieste",
  "todo.jumpTo.projects": "Progetti",
  "todo.jumpTo.tests": "Test",
  "todo.jumpTo.security": "Sicurezza",
  "todo.jumpTo.deadlines": "Scadenze",
  "todo.jumpTo.audit": "Auditor",
  "todo.jumpTo.checks": "Da rivedere",
  "todo.jumpTo.readings": "Letture",
  "todo.jumpTo.risks": "Rischi",
  "todo.jumpTo.meetings": "Sedute",
  "todo.jumpTo.audit_watch": "Auditor in corso",
  "todo.jumpTo.waiting": "In attesa di altri",
  "todo.jumpTo.setup": "Configurazione",
  "todo.jumpTo.conditions": "Condizioni",
  "todo.jumpTo.agenda": "Agenda",
  "todo.jumpTo.access": "Accessi",
} satisfies Source;
