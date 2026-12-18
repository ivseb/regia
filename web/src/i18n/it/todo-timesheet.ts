// «Da fare»: la decisione sul timesheet in linea, senza aprire la pagina del tempo. Le chiavi iniziano
// con «todo.ts.»: vedi web/src/i18n/GLOSSARIO.md.
import type { Source } from "../types";

export default {
  "todo.ts.approve": "Approva",
  "todo.ts.reject": "Respingi",
  "todo.ts.confirm": "Conferma il rifiuto",
  "todo.ts.cancel": "Annulla",
  "todo.ts.reason": "Motivo del rifiuto",
  "todo.ts.reasonHint": "Obbligatorio: la persona lo legge e corregge la settimana.",
  "todo.ts.reasonRequired": "Scrivi il motivo del rifiuto.",
  "todo.ts.open": "Apri il timesheet",
  "todo.ts.detail": "Ore per giorno",
  "todo.ts.total": "Totale: {time}",
  "todo.ts.approved": "Settimana di {member} approvata.",
  "todo.ts.rejected": "Settimana di {member} respinta: la persona può correggerla.",
} satisfies Source;
