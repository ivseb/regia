// «Chiedi il ritiro o una modifica» per il richiedente, a lavoro avviato (web/src/pages/AskWithdrawal.tsx).
import type { Source } from "../types";

export default {
  "chiediRitiro.title": "Ritirare o cambiare la richiesta",
  "chiediRitiro.teaser": "Ora la gestisce {who}. Vuoi ritirarla o cambiare qualcosa?",
  "chiediRitiro.open": "Chiedi il ritiro o una modifica…",
  "chiediRitiro.what": "Che cosa chiedi?",
  "chiediRitiro.withdraw": "Di ritirarla: non serve più",
  "chiediRitiro.change": "Di cambiarla: la rimandano a te in bozza",
  "chiediRitiro.why": "Perché?",
  "chiediRitiro.nextWithdraw":
    "La domanda va nei commenti della richiesta e {who} riceve una menzione. Se è d'accordo, la ritira: la richiesta finisce in «Ritirata» con il tuo motivo.",
  "chiediRitiro.nextChange":
    "La domanda va nei commenti della richiesta e {who} riceve una menzione. Se è d'accordo, te la rimanda in bozza e la modifichi tu.",
  "chiediRitiro.send": "Invia la domanda",
  "chiediRitiro.cancel": "Annulla",
  "chiediRitiro.dm": "il demand manager",
  "chiediRitiro.bodyWithdraw": "Chiedo di ritirare la richiesta.",
  "chiediRitiro.bodyChange": "Chiedo di poter cambiare la richiesta: rimandamela in bozza.",
  "chiediRitiro.done":
    "Fatto: la tua domanda è nei commenti. Decide {who}; riceverai un avviso quando la richiesta cambia fase.",
} satisfies Source;
