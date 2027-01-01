// Perché i soldi chiesti in più non sono ancora alla firma, e chi decide la chiusura di un progetto.
import type { Source } from "../types";

export default {
  "errors.validation.finance.ask_no_approved":
    "Il primo budget non è ancora approvato: i soldi in più si aggiungono lì, o dopo la firma.",
  "errors.validation.finance.ask_below_zero": "Non si può togliere più di quanto vale il budget.",
  "errors.validation.finance.ask_not_waiting": "Questa domanda di soldi non è più da inviare.",
  "errors.validation.finance.version_open":
    "C'è già un'altra versione del budget di quest'anno, in preparazione o alla firma: va conclusa o eliminata prima di farne una nuova.",
  "errors.validation.finance.ask_hidden":
    "Chi chiede i soldi non ha accesso al budget di questo lavoro: lo manda alla firma chi gestisce i budget.",
  "errors.validation.finance.ask_deferred": "Chi decide ha rinviato: {note}",
  "errors.validation.finance.ask_withdrawn": "Il budget è stato ritirato dalla firma: {note}",
  "errors.validation.sendback.business_closes":
    "La chiusura di questo progetto la decide il business: proponila, e deciderà dal portale.",
} satisfies Source;
