// Conferma dei passaggi importanti nella scheda (web/src/pages/Transitions.tsx, engine/go_back.go).
import type { Source } from "../types";

export default {
  "passaggi.confirm.start": "«{label}» porta {key} in «{to}»: il lavoro parte e si può cominciare a spendere.",
  "passaggi.confirm.close":
    "«{label}» porta {key} in «{to}», una fase finale: il processo non ha passaggi per uscirne.",
  "passaggi.confirm.cancel": "«{label}» porta {key} in «{to}»: il lavoro si ferma e chi segue {key} riceve un avviso.",
  "passaggi.confirm.reject":
    "«{label}» porta {key} in «{to}»: la decisione chiude la richiesta e il richiedente riceve un avviso.",
  "passaggi.override.line": "Lo forzi da amministratore: spetta a {roles}.",
  "passaggi.override.reason": "Perché forzi «{label}» (resta nella storia)",
  "passaggi.reserved.line": "spetta a {roles}.",
  "passaggi.undo": "Se è un errore, il responsabile può tornare indietro con «Correggi la fase», dal menu «Altro».",
  "passaggi.back.done": "Fatto: «{label}», ora è in «{phase}».",
  "passaggi.back.doneRequester": "Chi ha chiesto la ritrova nel portale con la tua motivazione.",
  "passaggi.back.reasonRequester": "Motivazione per «{label}»: la leggerà chi ha chiesto",
  "passaggi.go": "Conferma «{label}»",
} satisfies Source;
