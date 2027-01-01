import type { Source } from "../types";

// Eliminare un collegamento con uno strumento esterno: che cosa si perde e che cosa si può fare invece.
export default {
  "connections.delete.label": "Elimina",
  "connections.delete.question": "Eliminare il collegamento «{name}»? Non si può annullare.",
  "connections.delete.confirm": "Elimina il collegamento",
  "connections.delete.repositories": {
    one: "{count} repository esce da Regia",
    other: "{count} repository escono da Regia",
  },
  "connections.delete.projects": { one: "{count} progetto esce da Regia", other: "{count} progetti escono da Regia" },
  "connections.delete.units": { one: "{count} unità esce da Regia", other: "{count} unità escono da Regia" },
  "connections.delete.services": { one: "{count} servizio esce da Regia", other: "{count} servizi escono da Regia" },
  "connections.delete.links": {
    one: "Si perde {count} associazione con un'applicazione: collegando di nuovo lo strumento va rifatta",
    other: "Si perdono {count} associazioni con le applicazioni: collegando di nuovo lo strumento vanno rifatte",
  },
  "connections.delete.testSets": {
    one: "Si cancella {count} test set letto da qui",
    other: "Si cancellano {count} test set letti da qui",
  },
  "connections.delete.runs": {
    one: "Si cancella {count} esecuzione di test con il suo esito",
    other: "Si cancellano {count} esecuzioni di test con i loro esiti",
  },
  "connections.delete.defects": {
    one: "Si cancella {count} difetto letto da qui",
    other: "Si cancellano {count} difetti letti da qui",
  },
  "connections.delete.changes": {
    one: "Si cancella {count} change letto da qui",
    other: "Si cancellano {count} change letti da qui",
  },
  "connections.delete.incidents": {
    one: "Si cancella {count} incidente letto da qui",
    other: "Si cancellano {count} incidenti letti da qui",
  },
  "connections.delete.instead": "Per cambiare indirizzo o credenziali basta modificarli qui sotto.",
  "connections.delete.insteadActive":
    "Per cambiare indirizzo o credenziali basta modificarli qui sotto. Per fermare solo la lettura togli la spunta «Attiva» e salva: non si perde niente.",
} satisfies Source;
