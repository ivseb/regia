// Progetti e fornitori,: chi decide sui SAL, annullare
// un'accettazione, invitare il contatto del fornitore, scadenza del progetto,
// coerenza tra progetto, work package e richiesta, collegare una richiesta.
import type { Source } from "../types";

export default {
  "projects.amendments.decideWho": "Accetta o respinge il PM o il PMO del progetto.",
  "projects.amendments.revoke.open": "Annulla l'accettazione",
  "projects.amendments.revoke.reason": "Perché va annullata",
  "projects.amendments.revoke.confirm": "Conferma l'annullamento",
  "projects.amendments.revoke.keep": "Lascia com'è",
  "projects.amendments.revoke.done": "Accettazione annullata da {who} il {when}",
  "projects.amendments.revoke.claimHelp":
    "Il SAL torna respinto: non conta più per l'avanzamento né per gli importi, e il fornitore ne dichiara uno nuovo con i numeri giusti. Il contatto del fornitore riceve un avviso.",
  "projects.amendments.revoke.deliverableHelp":
    "Il deliverable torna da consegnare e il fornitore lo consegna di nuovo. Il contatto del fornitore riceve un avviso.",

  "projects.amendments.contact.noSupplier":
    "Il contatto è la persona del fornitore che dichiara i SAL e consegna i deliverable. Scegli il fornitore qui sopra.",
  "projects.amendments.contact.invitedNote":
    "{name} è invitata e non ha ancora accettato: il ruolo sul work package lo trova quando entra.",
  "projects.amendments.contact.invite": "Invita il contatto del fornitore",
  "projects.amendments.contact.inviteHelp":
    "Se la persona non è ancora in Regia, la inviti da qui: entra con il solo ruolo di contatto su questo work package e non vede il resto dell'organizzazione. Gli amministratori ricevono un avviso.",
  "projects.amendments.contact.name": "Nome e cognome",
  "projects.amendments.contact.email": "Email",
  "projects.amendments.contact.send": "Invita",
  "projects.amendments.contact.existing": "La persona era già in Regia: ora è il contatto del fornitore.",
  "projects.amendments.contact.emailed": "Invito mandato per email: la persona è il contatto del fornitore.",
  "projects.amendments.contact.notEmailed":
    "Invito pronto, ma la posta non è configurata: l'amministratore ha ricevuto un avviso e manda il link dalla scheda della persona.",

  "projects.scadenza.title": "Scadenza",
  "projects.scadenza.label": "Scadenza del progetto",
  "projects.scadenza.ofProject": "del progetto",
  "projects.scadenza.from.regulatory": "scadenza normativa della richiesta",
  "projects.scadenza.from.desired": "data desiderata della richiesta",
  "projects.scadenza.none": "Nessuna scadenza: il margine e il semaforo sulla scadenza non si calcolano",
  "projects.scadenza.save": "Salva la scadenza",
  "projects.scadenza.useRequest": "Usa quella della richiesta",
  "projects.scadenza.clear": "Togli la scadenza",
  "projects.scadenza.help":
    "Entro quando deve essere finito: serve al margine e al semaforo «La previsione supera la scadenza».",
  "projects.scadenza.helpRequest": "Ora vale quella della richiesta. Se il progetto ne ha una sua, scrivila qui.",
  "projects.scadenza.newHelp":
    "Entro quando deve essere finito, anche se la fine prevista è un'altra. Serve al margine e al semaforo; si può cambiare dopo dalla Panoramica.",
  "projects.scadenza.marker": "scadenza del progetto",
  "projects.overview.target.project": "Scadenza del progetto {date}",

  "projects.richieste.title": "Richieste del progetto",
  "projects.richieste.none": "Nessuna richiesta: il progetto è nato da zero.",
  "projects.richieste.additional": "Budget e interventi di questa richiesta non sono in questo progetto.",
  "projects.richieste.choose": "Scegli una richiesta approvata…",
  "projects.richieste.attach": "Collega una richiesta",
  "projects.richieste.noCandidates": "Nessuna richiesta approvata senza progetto da collegare.",
  "projects.richieste.help":
    "Le richieste approvate che non hanno ancora un progetto. I loro impatti diventano work package di questo progetto.",

  "projects.coerenza.title": "Cose che non tornano",
  "projects.coerenza.wp_started_project_planning": {
    one: "Un work package è già «{state}» ma il progetto è ancora in pianificazione. Verifica le condizioni di avvio.",
    other:
      "{count} work package sono già avviati ma il progetto è ancora in pianificazione. Verifica le condizioni di avvio.",
  },
  "projects.coerenza.open_wps_project_closed": {
    one: "Il progetto è chiuso o annullato ma un work package è ancora aperto: chiudilo o annullalo.",
    other: "Il progetto è chiuso o annullato ma {count} work package sono ancora aperti: chiudili o annullali.",
  },
  "projects.coerenza.request_behind":
    "Il progetto è in esecuzione ma la richiesta {key} è ancora «{state}»: portala in esecuzione.",
  "projects.coerenza.request_open_project_closed":
    "Il progetto è chiuso ma la richiesta {key} è ancora «{state}»: chiudila.",
  "projects.coerenza.request_open_project_cancelled":
    "Il progetto è annullato ma la richiesta {key} è ancora «{state}»: decidi se ritirarla o collegarla a un altro progetto.",
  "projects.coerenza.request_closed_project_open": "La richiesta {key} è già «{state}» ma il progetto è ancora aperto.",
  "projects.coerenza.items_outside_dates": {
    one: "Una voce del piano esce dalle date del progetto: sposta la voce o allarga le date.",
    other: "{count} voci del piano escono dalle date del progetto: sposta le voci o allarga le date.",
  },
  "projects.coerenza.deadline_after_regulatory":
    "La scadenza del progetto è dopo la scadenza normativa della richiesta ({date}).",
} satisfies Source;
