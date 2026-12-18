// Esecuzione di un caso: collegare o staccare il bug di un passo; l'esecuzione conclusa non si modifica.
import type { Source } from "../types";

export default {
  "testing.run.linkBug": "Collega un bug che c'è",
  "testing.run.linkBugPick": "Bug da collegare",
  "testing.run.linkBugNone": "Cerca un bug",
  "testing.run.linkBugGo": "Collega",
  "testing.run.linkBugCancel": "Annulla",
  "testing.run.unlinkBug": "Stacca",
  "testing.run.lockedNote": "Un'esecuzione conclusa non si modifica, perché fa prova.",
  "testing.run.lockedFix": "Per correggere, esegui di nuovo il caso dal ciclo.",
  "testing.run.lockedBugs":
    "I bug dei passi falliti si possono ancora creare, collegare o staccare: non cambiano l'esito.",
} satisfies Source;
