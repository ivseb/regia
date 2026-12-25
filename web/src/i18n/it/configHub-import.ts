// Importazione (/settings/import): che cosa legge chi non può importare niente.
import type { Source } from "../types";

export default {
  "configHub.import.denied": "Con i tuoi permessi qui non puoi importare niente. Ecco chi può farlo:",
  "configHub.import.who.work": "chi amministra l'organizzazione",
  "configHub.import.who.applications": "chi gestisce il catalogo delle applicazioni",
  "configHub.import.who.costs": "chi gestisce la finanza",
  "configHub.import.who.organization": "chi gestisce la finanza",
  "configHub.import.who.groups": "chi amministra l'organizzazione",
  "configHub.import.kind.groups": "Gruppi",
  "configHub.import.help.groups":
    "Un gruppo per riga. I ruoli si scrivono con il loro nome, separati da una virgola. Riempi una sola colonna tra gruppo aziendale e reparto, o nessuna se le persone le scegli a mano.",
  "configHub.import.sampleGroup": "Gruppo di esempio",
  "configHub.import.sampleGroupUnit": "Gruppo di un reparto",
  "configHub.import.ask": "Se serve a te, chiedi il permesso a chi amministra l'organizzazione.",
} satisfies Source;
