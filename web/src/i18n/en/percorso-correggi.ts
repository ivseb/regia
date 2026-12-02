import type { Translation } from "../types";
import type it from "../it/percorso-correggi";

export default {
  "percorso.correggi.title": "Correct the stage",
  "percorso.correggi.intro": "The request is in “{phase}”. If it ended up there by mistake, you can move it back to a stage it has already been through. You can only go back, so no check is skipped.",
  "percorso.correggi.teaser": "Is it in “{phase}” by mistake?",
  "percorso.correggi.open": "Correct the stage…",
  "percorso.correggi.where": "Which stage does it go back to?",
  "percorso.correggi.reason": "Why are you correcting it?",
  "percorso.correggi.reasonHelp": "Required: it stays in the request history and in the activity log.",
  "percorso.correggi.preview": "What happens",
  "percorso.correggi.p.moves": "{key} goes back to “{to}”.",
  "percorso.correggi.p.requester": "The requester, {name}, gets a notice, like everyone who follows the request.",
  "percorso.correggi.p.followers": "Everyone who follows the request gets a notice.",
  "percorso.correggi.p.approvals": {"one": "The pending approval is closed.", "other": "The {count} pending approvals are closed."},
  "percorso.correggi.p.noRules": "The entry rules of “{to}” do not run and the process does not change: no new version.",
  "percorso.correggi.p.history": "The history keeps: corrected by {name}, reason “{reason}”.",
  "percorso.correggi.p.reasonMissing": "…",
  "percorso.correggi.confirm": "Move back to “{to}”",
  "percorso.correggi.cancel": "Cancel",
  "percorso.correggi.done": "Done: the request is back in “{to}”.",
} satisfies Translation<typeof it>;
