// Errori della verifica per compiti, tema «Portale e progetti» (ondata-compiti-c.ts): «Chiedi un aggiornamento» al PM.
import type { Source } from "../types";

export default {
  "errors.validation.report.ask_update_no_manager": "Non c'è un PM a cui chiedere l'aggiornamento: indicalo tra le persone coinvolte.",
  "errors.validation.report.ask_update_self": "L'aggiornamento lo chiederesti a te stesso: aggiorna direttamente lo stato di avanzamento.",
  "errors.validation.report.ask_update_recent": "Hai già chiesto un aggiornamento nell'ultima ora.",
} satisfies Source;
