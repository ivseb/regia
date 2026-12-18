// Catalogo del portale visto dal richiedente: carte con ricerca, bozza per voce, «È questa» sulle richieste simili.
// Le chiavi iniziano con «work.»: vedi docs/development/texts-and-languages.md.
import type { Source } from "../types";

export default {
  "work.catalogo.search": "Cerca nel catalogo",
  "work.catalogo.searchPlaceholder": "Cerca, per esempio «accesso»",
  "work.catalogo.noMatch": "Nessuna voce corrisponde a «{text}».",
  "work.catalogo.other": "Altro",
  "work.catalogo.startNamed": "Inizia: {name}",
  "work.catalogo.stepN": "Passo {n}",
  "work.catalogo.missing": "Mancano alcune risposte obbligatorie: torna ai passi indicati con l'asterisco.",
  "work.catalogo.missingNamed": "Mancano risposte obbligatorie: {cosa}. Torna al passo dove si trovano e completale.",
  "work.catalogo.similarHint":
    "Forse qualcuno ha già chiesto la stessa cosa. Se è questa, aggiungiti: non serve duplicarla.",
  "work.catalogo.itIsThis": "È questa",
  "work.catalogo.notThis": "No, è diversa",
  "work.catalogo.supportText": "Ho la stessa esigenza: mi aggiungo a questa richiesta.",
} satisfies Source;
