// Sollecito e scadenza delle approvazioni (verifica di usabilità, G8): RitiraApprovazione.tsx, storia.
import type { Source } from "../types";

export default {
  "sollecito.button": "Sollecita",
  "sollecito.done": "Sollecito mandato a chi deve decidere.",
  "sollecito.doneOne": "Sollecito mandato a {names}.",
  "sollecito.doneMany": "Sollecito mandato a {count} persone: {names}.",
  "sollecito.last": "ultimo sollecito {when}",
  "sollecito.due": "da decidere entro il {date}",
  "sollecito.overdue": "scaduta il {date}",
  "sollecito.history": "ha sollecitato la decisione (fase {stage})",
  "sollecito.historyOverdue": "la decisione è scaduta (fase {stage}): avvisati chi decide e i responsabili dell'iter",
} satisfies Source;
