// Pubblicazione di un processo: le richieste ferme in una fase di cui la bozza cambia i passaggi in
// uscita passano alla versione nuova (area «configurazione»).
import type { Source } from "../types";

export default {
  "configurazione.sposta.editorAvviso": {
    one: "{count} richiesta è ferma in {phase} su una versione precedente: alla pubblicazione passerà alla versione nuova.",
    other:
      "{count} richieste sono ferme in {phase} su versioni precedenti: alla pubblicazione passeranno alla versione nuova.",
  },
  "configurazione.sposta.anteprimaNota": "Cambiano i passaggi in uscita da questa fase.",
} satisfies Source;
