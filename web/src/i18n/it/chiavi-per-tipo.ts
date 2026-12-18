// Chiavi con prefisso per tipo (migrazione 0230, engine/chiavi.go): le chiavi di prima nella pagina
// dell'elemento (ElementPage.tsx).
import type { Source } from "../types";

export default {
  "chiavi.precedenti.etichetta": "prima {keys}",
  "chiavi.precedenti.spiega":
    "Chiavi che l'elemento aveva prima della numerazione per tipo: link, ricerche e messaggi di commit che le usano portano ancora qui.",
} satisfies Source;
