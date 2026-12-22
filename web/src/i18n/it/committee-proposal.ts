// «Proponi al comitato»: web/src/pages/committees/ProposeCommittee.tsx, la voce del
// «Da fare» del segretario (TodoClosing.tsx) e il punto all'ordine del giorno della seduta (Governance.tsx).
import type { Source } from "../types";

export default {
  "committee.propose.open": "Proponi al comitato…",
  "committee.propose.menuHint": "Chiedi al segretario di mettere il punto all'ordine del giorno.",
  "committee.propose.title": "Proponi al comitato",
  "committee.propose.hint":
    "Un punto all'ordine del giorno lo mette il segretario del comitato. Qui gli scrivi che cosa chiedi di decidere: la proposta gli arriva tra le cose da fare, con un avviso.",
  "committee.propose.noBodies":
    "Nessun comitato ha sedute in programma. Il segretario deve prima fissarne una nel calendario degli organi.",
  "committee.propose.body": "Comitato",
  "committee.propose.bodyOption": "{name} — prossima seduta il {date}",
  "committee.propose.ask": "Che cosa chiedi di decidere?",
  "committee.propose.askHint":
    "Per esempio: approvare il budget di 100.000 euro, oppure prendere atto del cambio di fornitore.",
  "committee.propose.next":
    "La mette all'ordine del giorno {who}. Tu non devi fare altro: vedrai qui quando l'ha fatto.",
  "committee.propose.send": "Invia la proposta",
  "committee.propose.cancel": "Annulla",
  "committee.propose.sent": "Proposta inviata.",
  "committee.role.secretary": "il segretario {name}",
  "committee.role.chair": "il presidente {name}",
  "committee.status.title": "Proposte al comitato",
  "committee.status.open": "Proposta a «{body}» il {when}: la mette all'ordine del giorno {who}.",
  "committee.status.added": "Messa all'ordine del giorno di «{body}», seduta del {when}.",
  "committee.status.addedLink": "Apri la seduta",
  "committee.status.declined": "{who} non l'ha messa all'ordine del giorno di «{body}»: «{note}»",
  "committee.status.declinedNoBy": "Non è stata messa all'ordine del giorno di «{body}»: «{note}»",
  "committee.status.withdrawn": "Ritirata: non è più proposta a «{body}».",
  "committee.withdraw.open": "Ritira la proposta",
  "committee.withdraw.confirm":
    "Ritirare la proposta a «{body}»? {who} non la vedrà più tra le cose da fare e verrà avvisato. La richiesta non cambia fase e potrai riproporla.",
  "committee.withdraw.yes": "Sì, ritira",
  "committee.withdraw.no": "Annulla",
  "committee.status.ask": "Si chiede: «{ask}»",
  // Voce del «Da fare» del segretario.
  "committee.todo.kind": "Proposta per il comitato",
  "committee.todo.by": "Proposta di {name}",
  "committee.todo.for": "Per «{body}»",
  "committee.todo.add": "Aggiungila alla prossima seduta",
  "committee.todo.noMeeting": "Non ci sono sedute in programma: fissane una dal calendario degli organi.",
  "committee.todo.calendar": "Apri gli organi",
  "committee.todo.decline": "Non la aggiungo…",
  "committee.todo.declineWhy": "Perché non la aggiungi?",
  "committee.todo.declineWhat": "Chi l'ha proposta riceve un avviso e legge il tuo motivo.",
  "committee.todo.declineSend": "Invia il motivo",
  "committee.todo.added": "{key} è all'ordine del giorno della seduta del {date}.",
  "committee.todo.openMeeting": "Apri la seduta",
  // Il punto in seduta.
  "committee.item.ask": "Si chiede di decidere: {ask}",
  "committee.agenda.addedNotified": "Punto aggiunto. Persone avvisate: {count}.",
  "committee.agenda.addedLater": "Punto aggiunto. I membri lo leggeranno nella convocazione.",
  "committee.agenda.addedNobody": "Punto aggiunto. Nessuno da avvisare: la seduta non ha altri partecipanti.",
  // Avvisi.
  "committee.notif.proposal":
    "{actor} propone <b>{key}</b> per «{body}»: {ask}. La mette all'ordine del giorno il segretario.",
  "committee.notif.proposalAdded": "<b>{key}</b> è all'ordine del giorno della seduta «{title}» ({body}) del {date}",
  "committee.notif.proposalDeclined": "La proposta di <b>{key}</b> per «{body}» non è stata accolta: {reason}",
  "committee.notif.proposalWithdrawn":
    "{actor} ha ritirato la proposta di <b>{key}</b> per «{body}»: non c'è più niente da mettere all'ordine del giorno",
  "committee.notif.agendaAdded":
    "{actor} ha aggiunto «{item}» all'ordine del giorno della seduta «{title}» ({body}) del {date} alle {time}",
} satisfies Source;
