// Traduzione inglese di it/transitions.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/transitions";

export default {
  "transitions.confirm.start": "“{label}” moves {key} to “{to}”: work starts and money can start being spent.",
  "transitions.confirm.close": "“{label}” moves {key} to “{to}”, a final stage: the process has no step to leave it.",
  "transitions.confirm.cancel":
    "“{label}” moves {key} to “{to}”: work stops and everyone who follows {key} gets a notice.",
  "transitions.confirm.reject":
    "“{label}” moves {key} to “{to}”: the decision closes the request and the requester gets a notice.",
  "transitions.override.line": "You force it as administrator: it belongs to {roles}.",
  "transitions.override.many": "You override these as administrator: {who}.",
  "transitions.override.each": "{labels} is up to {roles}",
  "transitions.override.reason": "Why you force “{label}” (it stays in the history)",
  "transitions.reserved.line": "it belongs to {roles}.",
  "transitions.reserved.others": { one: "One other step", other: "{count} other steps" },
  "transitions.reserved.only": { one: "One step others take", other: "{count} steps others take" },
  "transitions.undo":
    "If it is a mistake, the person in charge can go back with “Correct the stage”, from the “More” menu.",
  "transitions.back.done": "Done: «{label}», it is now in «{phase}».",
  "transitions.back.doneRequester": "The requester finds it in the portal with your reason.",
  "transitions.back.reasonRequester": "Reason for «{label}»: the requester will read it",
  "transitions.go": "Confirm “{label}”",
} satisfies Translation<typeof it>;
