// Verifica per compiti, seconda ondata (C): le regole e le proposte della scorecard a parole, «Coinvolgi un
// team» dalla sintesi, chi deve stimare gli impatti (con «Sollecita»), la stima nel budget proposto e chi
// decide, lo stato dei progetti dalla graduatoria, «Impatti nel tempo» sulla richiesta, il fornitore del
// work package, le notifiche del portale e l'aiuto sotto i commenti. Le chiavi iniziano con «ondata2.c.».
import type { Source } from "../types";

export default {
  // Regole di «Cosa succede dopo» e proposte della scorecard: i codici restano in un dettaglio per esperti.
  "ondata2.c.rules.expert": "Come sono scritte le regole",
  "ondata2.c.rules.expertHint": "Per chi configura i processi: le condizioni con i nomi dei dati.",
  "ondata2.c.rules.expertLine": "{rule}: {when}",
  "ondata2.c.eval.proposed": "· proposto {value} perché {reason}",

  // «Coinvolgi un team» dalla sintesi, ed etichette visibili nel modulo dell'analisi.
  "ondata2.c.impacts.add": "Coinvolgi un team: aggiungi un impatto",
  "ondata2.c.impacts.addHint": "Scegli l'applicazione da modificare: il team che la segue riceve l'impatto da stimare.",
  "ondata2.c.analysis.application": "Applicazione",
  "ondata2.c.analysis.changeKind": "Tipo di modifica",

  // Passaggio fermo per le stime: chi deve stimare, e il sollecito.
  "ondata2.c.estimates.title": "Stime che mancano",
  "ondata2.c.estimates.waitWho": "Stima di {application} attesa dal team {team} ({who})",
  "ondata2.c.estimates.waitTeam": "Stima di {application} attesa dal team {team}",
  "ondata2.c.estimates.noTeam": "Stima di {application}: l'impatto non ha un team, indicalo nell'impatto",
  "ondata2.c.estimates.where": "Il team la dà dall'impatto, che trova nel suo «Da fare».",
  "ondata2.c.estimates.nudge": "Sollecita",
  "ondata2.c.estimates.nudgeAria": "Sollecita la stima di {application} a {who}",
  "ondata2.c.estimates.sent": "Sollecito mandato a {who}.",
  "ondata2.c.estimates.already": "Già sollecitato nelle ultime 24 ore.",
  "ondata2.c.estimates.none": "Le stime sono arrivate: ricarica la pagina.",

  // Budget proposto dalla richiesta: la stima come prima riga, e chi decide dopo l'invio.
  "ondata2.c.budget.estimate": "Stima della richiesta: {range}.",
  "ondata2.c.budget.estimateUsed": "La prima riga parte dalla stima massima: correggila o dividila se serve.",
  "ondata2.c.budget.noEstimate": "La richiesta non ha ancora una stima: scrivi l'importo a mano.",
  "ondata2.c.budget.decides": "In approvazione: decide {who}.",
  "ondata2.c.budget.decidesHint": "Lo trova nel suo «Da fare»; quando decide, l'esito compare qui e sulla richiesta.",
  "ondata2.c.budget.approverRole": "{name} ({role})",

  // Graduatoria: lo stato dei progetti in vista.
  "ondata2.c.ranking.projects": "Stato dei progetti",
  "ondata2.c.ranking.projectsHint": "I semafori dei progetti in corso: tempi, budget, rischi.",

  // Richiesta: gli impatti nel tempo (il piano del lavoro è quello del progetto).
  "ondata2.c.plan.tab": "Impatti nel tempo",
  "ondata2.c.plan.path": "demand / {key} / impatti nel tempo",
  "ondata2.c.plan.analysisLink": "Impatti nel tempo",

  // Work package affidato a un fornitore.
  "ondata2.c.supplier.choose": "Scegli il fornitore per coinvolgerlo",
  "ondata2.c.supplier.chooseHint":
    "Il fornitore si sceglie nella riga «Fornitore» qui sopra. Poi «Coinvolgi il team» glielo propone: il suo contatto lo accetta, dichiara i SAL e consegna i deliverable.",
  "ondata2.c.supplier.chooseGo": "Scegli il fornitore",
  "ondata2.c.supplier.contract": "Contratto",
  "ondata2.c.supplier.contractLinked": "Contratto collegato",
  "ondata2.c.supplier.contractNote": "Dal registro dei contratti ICT del fornitore.",

  // Notifiche per chi usa solo il portale.
  "ondata2.c.notif.portalTitle": "Le tue notifiche",
  "ondata2.c.notif.portalIntro":
    "Qui trovi cosa è successo alle tue richieste: quando tornano da te, quando sono approvate o respinte, i commenti.",
  "ondata2.c.notif.portalBack": "Torna alle tue richieste",
  "ondata2.c.notif.back": "{key} è tornata da te: guarda cosa serve e rimandala",
  "ondata2.c.notif.approved": "{key} è stata approvata",
  "ondata2.c.notif.closed": "{key} è conclusa",
  "ondata2.c.notif.stopped": "{key} non andrà avanti: {to}",
  "ondata2.c.notif.moved": "{key} è andata avanti: ora è in «{to}»",
  "ondata2.c.notif.groupBack": "È tornata da te",
  "ondata2.c.notif.groupApproved": "Approvata",
  "ondata2.c.notif.groupStopped": "{to}",
  "ondata2.c.notif.groupClosed": "Conclusa",
  "ondata2.c.notif.groupMoved": "Ora è in «{to}»",
  "ondata2.c.notif.kind.audit.label": "Audit",
  "ondata2.c.notif.kind.audit.hint": "Richieste di evidenza, risposte e rilievi dello spazio dell'auditor",
  "ondata2.c.notif.estimateNudge": "{actor} aspetta la stima dell'impatto {key}",

  // Aiuto sotto il campo dei commenti.
  "ondata2.c.description.help": "Puoi incollare link e fare elenchi con «-».",
  "ondata2.c.comments.helpSend":
    "Puoi incollare link, fare elenchi con «-» e citare qualcuno con @. ⌘/Ctrl+Invio per inviare.",
  "ondata2.c.notif.docNudge": "{actor} aspetta il documento «{document}» del progetto {project}",
} satisfies Source;
