// «Proponi al comitato» (verifica di usabilità, C33, C37, C39): web/src/pages/ProponiComitato.tsx, la voce del
// «Da fare» del segretario (DaFareChiusura.tsx) e il punto all'ordine del giorno della seduta (Governance.tsx).
import type { Source } from "../types";

export default {
  "comitato.propose.open": "Proponi al comitato…",
  "comitato.propose.menuHint": "Chiedi al segretario di mettere il punto all'ordine del giorno.",
  "comitato.propose.title": "Proponi al comitato",
  "comitato.propose.hint":
    "Un punto all'ordine del giorno lo mette il segretario del comitato. Qui gli scrivi che cosa chiedi di decidere: la proposta gli arriva tra le cose da fare, con un avviso.",
  "comitato.propose.noBodies":
    "Nessun comitato ha sedute in programma. Il segretario deve prima fissarne una nel calendario degli organi.",
  "comitato.propose.body": "Comitato",
  "comitato.propose.bodyOption": "{name} — prossima seduta il {date}",
  "comitato.propose.ask": "Che cosa chiedi di decidere?",
  "comitato.propose.askHint":
    "Per esempio: approvare il budget di 100.000 euro, oppure prendere atto del cambio di fornitore.",
  "comitato.propose.next":
    "La mette all'ordine del giorno {who}. Tu non devi fare altro: vedrai qui quando l'ha fatto.",
  "comitato.propose.send": "Invia la proposta",
  "comitato.propose.cancel": "Annulla",
  "comitato.propose.sent": "Proposta inviata.",
  "comitato.role.secretary": "il segretario {name}",
  "comitato.role.chair": "il presidente {name}",
  "comitato.status.title": "Proposte al comitato",
  "comitato.status.open": "Proposta a «{body}» il {when}: la mette all'ordine del giorno {who}.",
  "comitato.status.added": "Messa all'ordine del giorno di «{body}», seduta del {when}.",
  "comitato.status.addedLink": "Apri la seduta",
  "comitato.status.declined": "{who} non l'ha messa all'ordine del giorno di «{body}»: «{note}»",
  "comitato.status.declinedNoBy": "Non è stata messa all'ordine del giorno di «{body}»: «{note}»",
  "comitato.status.withdrawn": "Ritirata: non è più proposta a «{body}».",
  "comitato.withdraw.open": "Ritira la proposta",
  "comitato.withdraw.confirm":
    "Ritirare la proposta a «{body}»? {who} non la vedrà più tra le cose da fare e verrà avvisato. La richiesta non cambia fase e potrai riproporla.",
  "comitato.withdraw.yes": "Sì, ritira",
  "comitato.withdraw.no": "Annulla",
  "comitato.status.ask": "Si chiede: «{ask}»",
  // Voce del «Da fare» del segretario.
  "comitato.todo.kind": "Proposta per il comitato",
  "comitato.todo.by": "Proposta di {name}",
  "comitato.todo.for": "Per «{body}»",
  "comitato.todo.add": "Aggiungila alla prossima seduta",
  "comitato.todo.noMeeting": "Non ci sono sedute in programma: fissane una dal calendario degli organi.",
  "comitato.todo.calendar": "Apri gli organi",
  "comitato.todo.decline": "Non la aggiungo…",
  "comitato.todo.declineWhy": "Perché non la aggiungi?",
  "comitato.todo.declineWhat": "Chi l'ha proposta riceve un avviso e legge il tuo motivo.",
  "comitato.todo.declineSend": "Invia il motivo",
  "comitato.todo.added": "{key} è all'ordine del giorno della seduta del {date}.",
  "comitato.todo.openMeeting": "Apri la seduta",
  // Il punto in seduta.
  "comitato.item.ask": "Si chiede di decidere: {ask}",
  "comitato.agenda.addedNotified": "Punto aggiunto. Persone avvisate: {count}.",
  "comitato.agenda.addedLater": "Punto aggiunto. I membri lo leggeranno nella convocazione.",
  "comitato.agenda.addedNobody": "Punto aggiunto. Nessuno da avvisare: la seduta non ha altri partecipanti.",
  // Avvisi.
  "comitato.notif.proposal":
    "{actor} propone <b>{key}</b> per «{body}»: {ask}. La mette all'ordine del giorno il segretario.",
  "comitato.notif.proposalAdded": "<b>{key}</b> è all'ordine del giorno della seduta «{title}» ({body}) del {date}",
  "comitato.notif.proposalDeclined": "La proposta di <b>{key}</b> per «{body}» non è stata accolta: {reason}",
  "comitato.notif.proposalWithdrawn":
    "{actor} ha ritirato la proposta di <b>{key}</b> per «{body}»: non c'è più niente da mettere all'ordine del giorno",
  "comitato.notif.agendaAdded":
    "{actor} ha aggiunto «{item}» all'ordine del giorno della seduta «{title}» ({body}) del {date} alle {time}",
} satisfies Source;
