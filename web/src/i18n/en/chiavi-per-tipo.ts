// Chiavi con prefisso per tipo (migrazione 0230, engine/chiavi.go): le chiavi di prima nella pagina
// dell'elemento (ElementPage.tsx).
import type { Translation } from "../types";
import type it from "../it/chiavi-per-tipo";

export default {
  "chiavi.precedenti.etichetta": "formerly {keys}",
  "chiavi.precedenti.spiega":
    "Keys this item had before per-type numbering: links, searches and commit messages that use them still lead here.",
} satisfies Translation<typeof it>;
