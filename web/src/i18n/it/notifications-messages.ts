// Testi dei gruppi di chiavi «notifications.activity.», «notifications.messages.», «notifications.meeting.».
import type { Source } from "../types";

export default {
  // Attività
  "notifications.activity.intro":
    "Gli avvisi su ciò che succede intorno a te. Quelli che corrispondono a qualcosa che aspetta una tua azione portano il rimando «È in Da fare»: lì si agisce.",
  "notifications.activity.inDaFare": "È in Da fare",

  // Notifiche per chi usa solo il portale.
  "notifications.messages.portalTitle": "Le tue notifiche",
  "notifications.messages.portalIntro":
    "Qui trovi cosa è successo alle tue richieste: quando tornano da te, quando sono approvate o respinte, i commenti.",
  "notifications.messages.portalBack": "Torna alle tue richieste",
  "notifications.messages.back": "{key} è tornata da te: guarda cosa serve e rimandala",
  "notifications.messages.approved": "{key} è stata approvata",
  "notifications.messages.closed": "{key} è conclusa",
  "notifications.messages.stopped": "{key} non andrà avanti: {to}",
  "notifications.messages.moved": "{key} è andata avanti: ora è in «{to}»",
  "notifications.messages.groupBack": "È tornata da te",
  "notifications.messages.groupApproved": "Approvata",
  "notifications.messages.groupStopped": "{to}",
  "notifications.messages.groupClosed": "Conclusa",
  "notifications.messages.groupMoved": "Ora è in «{to}»",
  "notifications.messages.kind.audit.label": "Audit",
  "notifications.messages.kind.audit.hint": "Richieste di evidenza, risposte e rilievi dello spazio dell'auditor",
  "notifications.messages.estimateNudge": "{actor} aspetta la stima dell'impatto {key}",
  "notifications.messages.docNudge": "{actor} aspetta il documento «{document}» del progetto {project}",

  // Avviso ai partecipanti di una seduta (organizationNotices.tsx, notify/meetings.go).
  "notifications.meeting.notif.label": "Sedute dei comitati",
  "notifications.meeting.notif.hint":
    "Una seduta di un tuo organo è stata fissata, spostata, ha un altro luogo o è stata annullata.",
  "notifications.meeting.notif.scheduled": "{actor} ha fissato una seduta di {body} il <b>{date} alle {time}</b>",
  "notifications.meeting.notif.series_scheduled":
    "{actor} ha fissato <b>{count} sedute</b> di {body}: la prima è il <b>{date} alle {time}</b>",
  "notifications.meeting.notif.moved":
    "{actor} ha spostato la seduta <b>{title}</b> ({body}) dal {before_date} alle {before_time} al <b>{date} alle {time}</b>",
  "notifications.meeting.notif.relocated":
    "{actor} ha cambiato luogo o collegamento della seduta <b>{title}</b> ({body}) del {date} alle {time}",
  "notifications.meeting.notif.cancelled":
    "{actor} ha <d>annullato</d> la seduta <b>{title}</b> ({body}) del {date} alle {time}: {reason}",
  "notifications.meeting.notif.series_moved":
    "{actor} ha cambiato <b>{count} sedute</b> di {body}: la prima è il <b>{date} alle {time}</b>",
  "notifications.meeting.notif.series_cancelled":
    "{actor} ha <d>annullato</d> <b>{count} sedute</b> di {body}, dal {date}: {reason}",
  "notifications.meeting.notif.booking_removed":
    "{actor} ha <d>tolto</d> {key} dall'ordine del giorno di {body} del <b>{date}</b>: la prenotazione è annullata{why}",
  "notifications.meeting.notif.why": ". Motivo: {reason}",
  "notifications.meeting.notif.plain": "Novità sulla seduta <b>{title}</b> ({body}) del {date}",
} satisfies Source;
