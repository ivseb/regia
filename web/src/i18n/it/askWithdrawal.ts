// «Chiedi il ritiro o una modifica» per il richiedente, a lavoro avviato (web/src/pages/demand/AskWithdrawal.tsx).
import type { Source } from "../types";

export default {
  "askWithdrawal.title": "Ritirare o cambiare la richiesta",
  "askWithdrawal.teaser": "Ora la gestisce {who}. Vuoi ritirarla o cambiare qualcosa?",
  "askWithdrawal.open": "Chiedi il ritiro o una modifica…",
  "askWithdrawal.what": "Che cosa chiedi?",
  "askWithdrawal.withdraw": "Di ritirarla: non serve più",
  "askWithdrawal.change": "Di cambiarla: la rimandano a te in bozza",
  "askWithdrawal.why": "Perché?",
  "askWithdrawal.nextWithdraw":
    "La domanda va nei commenti della richiesta e {who} riceve una menzione. Se è d'accordo, la ritira: la richiesta finisce in «Ritirata» con il tuo motivo.",
  "askWithdrawal.nextChange":
    "La domanda va nei commenti della richiesta e {who} riceve una menzione. Se è d'accordo, te la rimanda in bozza e la modifichi tu.",
  "askWithdrawal.send": "Invia la domanda",
  "askWithdrawal.cancel": "Annulla",
  "askWithdrawal.dm": "il demand manager",
  "askWithdrawal.bodyWithdraw": "Chiedo di ritirare la richiesta.",
  "askWithdrawal.bodyChange": "Chiedo di poter cambiare la richiesta: rimandamela in bozza.",
  "askWithdrawal.done":
    "Fatto: la tua domanda è nei commenti. Decide {who}; riceverai un avviso quando la richiesta cambia fase.",
} satisfies Source;
