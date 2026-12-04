// Verifica per compiti, tema «Partenza e Da fare»: profili specialistici in «Per Regia sei», sezioni
// nuove di «Da fare» (sedute, rischi, richieste dell'auditor del perimetro), conferme con il link a
// dove si continua, voce di menu «Comitati», epic senza story nel backlog.
import type { Source } from "../types";

export default {
  "ondata.compiti.nav.committees": "Comitati",

  // «Per Regia sei»: chi siede in un organo.
  "ondata.compiti.ruolo.committee.chair": "Presidente del {body}",
  "ondata.compiti.ruolo.committee.secretary": "Segretario del {body}",
  "ondata.compiti.ruolo.committee.member": "Membro del {body}",
  "ondata.compiti.ruolo.committee.next.chair": "Convoca le sedute, decidi i punti all'ordine del giorno e approva il verbale: le sedute che aspettano te sono qui sotto, in «Sedute».",
  "ondata.compiti.ruolo.committee.next.secretary": "Prepara l'ordine del giorno, convoca, registra le decisioni e scrivi il verbale: le sedute che aspettano te sono qui sotto, in «Sedute».",
  "ondata.compiti.ruolo.committee.next.member": "Partecipa alle sedute e decidi i punti all'ordine del giorno.",
  "ondata.compiti.ruolo.committee.link": "Apri le sedute",

  // «Per Regia sei»: ruoli specialistici.
  "ondata.compiti.ruolo.risk.name": "Risk manager",
  "ondata.compiti.ruolo.risk.next": "Valuta i rischi appena segnalati e segui i trattamenti: quelli che aspettano te sono qui sotto, in «Rischi da valutare o da trattare».",
  "ondata.compiti.ruolo.risk.link": "Apri il registro dei rischi",
  "ondata.compiti.ruolo.compliance.name": "Compliance officer",
  "ondata.compiti.ruolo.compliance.next": "Tieni sotto controllo i controlli del perimetro: valida le evidenze e segui le richieste dell'auditor e le loro scadenze.",
  "ondata.compiti.ruolo.compliance.link": "Apri la conformità",
  "ondata.compiti.ruolo.dpo.name": "DPO",
  "ondata.compiti.ruolo.dpo.next": "Tieni aggiornato il registro dei trattamenti e le DPIA, e notifica le violazioni dei dati entro 72 ore.",
  "ondata.compiti.ruolo.dpo.link": "Apri la privacy",
  "ondata.compiti.ruolo.auditor.name": "Auditor",
  "ondata.compiti.ruolo.auditor.next": "Apri un incarico, estrai i campioni, chiedi le evidenze ai responsabili e registra i rilievi.",
  "ondata.compiti.ruolo.auditor.link": "Apri lo spazio dell'auditor",
  "ondata.compiti.ruolo.architect.name": "Architetto",
  "ondata.compiti.ruolo.architect.next": "Tieni aggiornate applicazioni e asset e guarda gli impatti delle richieste sulle applicazioni.",
  "ondata.compiti.ruolo.architect.link": "Apri l'architettura",
  "ondata.compiti.ruolo.tester.name": "Tester",
  "ondata.compiti.ruolo.tester.next": "Esegui i casi di test che ti assegnano: li trovi qui sotto, in «Test da eseguire».",
  "ondata.compiti.ruolo.tester.link": "Apri i test",
  "ondata.compiti.ruolo.continuity.name": "Continuità operativa",
  "ondata.compiti.ruolo.continuity.next": "Tieni aggiornate le BIA e i piani di continuità e organizza le prove.",
  "ondata.compiti.ruolo.continuity.link": "Apri la continuità",
  "ondata.compiti.ruolo.security.name": "Sicurezza operativa",
  "ondata.compiti.ruolo.security.next": "Segui le vulnerabilità assegnate a te e quelle scadute dei team, approva le azioni consentite nel CI e segnala i rischi che vedi.",
  "ondata.compiti.ruolo.security.link": "Apri le vulnerabilità",
  "ondata.compiti.ruolo.incident.name": "Incident manager",
  "ondata.compiti.ruolo.incident.next": "Classifica gli incidenti e rispetta le scadenze delle notifiche alle autorità.",
  "ondata.compiti.ruolo.incident.link": "Apri gli incidenti",
  "ondata.compiti.ruolo.knowledge.name": "Revisore dei documenti",
  "ondata.compiti.ruolo.knowledge.next": "Rivedi e approva i documenti che ti assegnano: li trovi qui sotto, in «Da rivedere e approvare».",
  "ondata.compiti.ruolo.knowledge.link": "Apri i documenti",

  // Sezioni nuove di «Da fare».
  "ondata.compiti.sec.meetings": "Sedute",
  "ondata.compiti.hint.meetings": "Le sedute dei comitati di cui sei presidente o segretario: ordine del giorno da preparare, convocazione, seduta da registrare, verbale da scrivere o da approvare.",
  "ondata.compiti.sec.risks": "Rischi da valutare o da trattare",
  "ondata.compiti.hint.risks": "Rischi appena segnalati da valutare, e rischi di cui sei titolare con il trattamento da scegliere, scaduto o da rivedere.",
  "ondata.compiti.sec.auditWatch": "Richieste dell'auditor in corso",
  "ondata.compiti.hint.auditWatch": "In sola lettura: le richieste dell'auditor aperte sui controlli del perimetro, rivolte ai responsabili, con le scadenze.",

  "ondata.compiti.kind.update_asked": "Ti hanno chiesto un aggiornamento dello status report",
  "ondata.compiti.update.write": "Scrivi lo status report",
  "ondata.compiti.kind.project_setup": "Approvata: il progetto è da impostare",
  "ondata.compiti.kind.risk_assess": "Rischio da valutare",
  "ondata.compiti.kind.risk_treat": "Trattamento da scegliere",
  "ondata.compiti.kind.risk_treatment_late": "Trattamento scaduto",
  "ondata.compiti.kind.risk_review": "Rischio da rivedere",
  "ondata.compiti.kind.meeting_agenda": "Ordine del giorno da preparare",
  "ondata.compiti.kind.meeting_convene": "Seduta da convocare",
  "ondata.compiti.kind.meeting_record": "Seduta da registrare",
  "ondata.compiti.kind.meeting_minutes": "Verbale da scrivere",
  "ondata.compiti.kind.meeting_approve": "Verbale da approvare",
  "ondata.compiti.kind.audit_watch": "Richiesta dell'auditor",

  "ondata.compiti.setup.context": "Progetto {key} · {title}",
  "ondata.compiti.setup.go": "Imposta il progetto {key}",
  "ondata.compiti.setup.openRequest": "Apri la richiesta",

  "ondata.compiti.risk.reportedBy": "Segnalato da {name}",
  "ondata.compiti.risk.assess": "Valuta il rischio",
  "ondata.compiti.risk.treat": "Scegli il trattamento",
  "ondata.compiti.risk.treatmentLate": "Aggiorna il trattamento",
  "ondata.compiti.risk.review": "Rivedi il rischio",

  "ondata.compiti.meeting.when": "Seduta del {date}",
  "ondata.compiti.meeting.agenda": "Prepara l'ordine del giorno",
  "ondata.compiti.meeting.convene": "Convoca la seduta",
  "ondata.compiti.meeting.record": "Registra la seduta",
  "ondata.compiti.meeting.minutes": "Scrivi il verbale",
  "ondata.compiti.meeting.approve": "Approva il verbale",

  "ondata.compiti.audit.to": "Rivolta a {name}",
  "ondata.compiti.audit.open": "Apri il controllo",

  // Conferme con il link a dove si continua.
  "ondata.compiti.done.epic": "È nato l'epic {key} sulla board {board}.",
  "ondata.compiti.done.addStories": "Aggiungi le story",
  "ondata.compiti.done.open": "Apri {key}",

  // Che cosa si decide.
  "ondata.compiti.decision.budget": "Approvazione del budget {year} (v{version})",
  "ondata.compiti.decision.budgetPlain": "Approvazione del budget",
  "ondata.compiti.decision.transfer": "Approvazione di uno spostamento di budget",
  "ondata.compiti.decision.change": "Approvazione di una change request",
  "ondata.compiti.decision.request": "Approvazione della richiesta",

  // Backlog.
  "ondata.compiti.backlog.emptyEpics": "Epic senza story",
  "ondata.compiti.backlog.emptyEpicsHint": "Gli epic non stanno negli sprint: apri l'epic e aggiungi le story, che poi pianifichi qui.",
  "ondata.compiti.backlog.addStoriesTo": "Aggiungi le story a {key}",
} satisfies Source;
