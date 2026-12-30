// Change di esercizio (docs/change.md): scheda dell'elemento, verifiche dopo il rilascio.
import type { Source } from "../types";

export default {
  "change.tab": "Change",
  "change.open": "Apri il change",
  "change.facts": "Il change",
  "change.number": "Numero",
  "change.rollbackPlan": "Strategia di rollback",
  "change.externalNumber":
    "Il numero {number} è stato scritto a mano o arriva da un altro sistema. In Regia il change si chiama {key}: qui si compilano finestra e piano e si chiede l'autorizzazione, che vale per il gate di rilascio.",
  "change.plan.title": "Finestra e piano",
  "change.plan.noWindow": "La finestra dell'intervento non è ancora indicata.",
  "change.plan.noRollback": "La strategia di rollback non è ancora scritta.",
  "change.plan.fill": "Indica finestra e piano",
  "change.plan.edit": "Modifica finestra e piano",
  "change.plan.help":
    "Quando comincia e quando finisce l'intervento, con giorno e ora, e come si torna indietro se va male. Servono prima di chiedere l'autorizzazione.",
  "change.plan.start": "Inizio della finestra",
  "change.plan.end": "Fine della finestra",
  "change.plan.rollback": "Come si torna indietro (strategia di rollback)",
  "change.plan.save": "Salva",
  "change.plan.cancel": "Annulla",
  "change.plan.whoCan":
    "Finestra e piano li scrive chi segue il change: {who}. Se non è lui, lo può fare anche chi pianifica i rilasci (ruolo Release manager) o chi amministra Regia.",
  "change.plan.nobody":
    "Finestra e piano li scrive chi pianifica i rilasci (ruolo Release manager) o chi amministra Regia: nessuno ha ancora un ruolo su questo change.",
  "change.plan.closed":
    "Per scriverlo il change deve tornare «Registrato»: succede quando chi ha chiesto l'autorizzazione la ritira.",
  "change.observation": "Osservazione",
  "change.observationUntil": "fino al {date}",
  "change.outcome": "Esito",
  "change.authorization": "Autorizzazione",
  "change.releases": "Rilasci collegati",
  "change.noReleases": "Nessun rilascio collegato.",
  "change.openCertification": "Apri la certificazione",
  "change.checks": "Verifiche dopo il rilascio",
  "change.checksSummary": "{open} senza esito · {failed} negative",
  "change.checksHandedOver": {
    one: "Il change è «{state}» ma 1 verifica non ha un esito.",
    other: "Il change è «{state}» ma {count} verifiche non hanno un esito.",
  },
  "change.checkOutcome": "Esito della verifica: {item}",
  "change.checkNote": "Nota della verifica: {item}",
  "change.checkSave": "Registra",
  "change.outcome.todo": "Da fare",
  "change.outcome.ok": "Ok",
  "change.outcome.ko": "Negativa",
  "change.outcome.not_applicable": "Non applicabile",
} satisfies Source;
