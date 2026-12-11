// Errori del change di esercizio (docs/change.md).
import type { Source } from "../types";

export default {
  "errors.validation.change.number_taken": "Il numero {number} è già di un altro change.",
  "errors.validation.change.application": "Indica applicazioni del catalogo: un elemento di un altro tipo non si può collegare.",
  "errors.validation.change.window": "Data e ora non valide: usa il formato 2026-12-12T22:00:00+01:00.",
  "errors.validation.change.plan_closed": "Finestra e piano si scrivono finché il change è «Registrato», cioè prima di chiedere l'autorizzazione.",
  "errors.validation.change.window_order": "La fine della finestra deve venire dopo l'inizio.",
  "errors.validation.change.verifications_closed": "Le verifiche si registrano mentre il change è in osservazione.",
  "errors.validation.change.verification_outcome": "Esito non ammesso: da fare, ok, ko oppure non applicabile.",
  "errors.validation.change.verification_remove": "Si toglie solo una voce non ancora decisa.",
  "errors.validation.change.links_closed": "Le applicazioni si cambiano finché il change non è chiuso.",
} satisfies Source;
