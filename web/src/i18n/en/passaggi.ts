// Confirmation of important stage changes on the item page (web/src/pages/Transitions.tsx, engine/go_back.go).
import type { Translation } from "../types";
import type it from "../it/passaggi";

export default {
  "passaggi.confirm.start": "“{label}” moves {key} to “{to}”: work starts and money can start being spent.",
  "passaggi.confirm.close": "“{label}” moves {key} to “{to}”, a final stage: the process has no step to leave it.",
  "passaggi.confirm.cancel":
    "“{label}” moves {key} to “{to}”: work stops and everyone who follows {key} gets a notice.",
  "passaggi.confirm.reject":
    "“{label}” moves {key} to “{to}”: the decision closes the request and the requester gets a notice.",
  "passaggi.override.line": "You force it as administrator: it belongs to {roles}.",
  "passaggi.override.reason": "Why you force “{label}” (it stays in the history)",
  "passaggi.reserved.line": "it belongs to {roles}.",
  "passaggi.undo":
    "If it is a mistake, the person in charge can go back with “Correct the stage”, from the “More” menu.",
  "passaggi.back.done": "Done: «{label}», it is now in «{phase}».",
  "passaggi.back.doneRequester": "The requester finds it in the portal with your reason.",
  "passaggi.back.reasonRequester": "Reason for «{label}»: the requester will read it",
  "passaggi.go": "Confirm “{label}”",
} satisfies Translation<typeof it>;
