// Conferma dei passaggi importanti nella scheda (web/src/pages/elements/Transitions.tsx, engine/go_back.go).
import type { Source } from "../types";

export default {
  "transitions.confirm.start": "«{label}» porta {key} in «{to}»: il lavoro parte e si può cominciare a spendere.",
  "transitions.confirm.close":
    "«{label}» porta {key} in «{to}», una fase finale: il processo non ha passaggi per uscirne.",
  "transitions.confirm.cancel":
    "«{label}» porta {key} in «{to}»: il lavoro si ferma e chi segue {key} riceve un avviso.",
  "transitions.confirm.reject":
    "«{label}» porta {key} in «{to}»: la decisione chiude la richiesta e il richiedente riceve un avviso.",
  "transitions.override.line": "Lo forzi da amministratore: spetta a {roles}.",
  "transitions.override.many": "Li forzi da amministratore: {who}.",
  "transitions.override.each": "{labels} spetta a {roles}",
  "transitions.override.reason": "Perché forzi «{label}» (resta nella storia)",
  "transitions.reserved.line": "spetta a {roles}.",
  "transitions.reserved.others": { one: "Un altro passaggio", other: "Altri {count} passaggi" },
  "transitions.reserved.only": { one: "Un passaggio che fanno altri", other: "{count} passaggi che fanno altri" },
  "transitions.undo": "Se è un errore, il responsabile può tornare indietro con «Correggi la fase», dal menu «Altro».",
  "transitions.back.done": "Fatto: «{label}», ora è in «{phase}».",
  "transitions.back.doneRequester": "Chi ha chiesto la ritrova nel portale con la tua motivazione.",
  "transitions.back.reasonRequester": "Motivazione per «{label}»: la leggerà chi ha chiesto",
  "transitions.go": "Conferma «{label}»",
} satisfies Source;
