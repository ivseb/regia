import type { Translation } from "../types";
import type it from "../it/percorso-correggi";

export default {
  "percorso.correggi.title": "Correct the stage",
  "percorso.correggi.intro":
    "Is “{phase}” a mistake? You can move {key} back to a stage it has already been through. You can only go back, so no check is skipped.",
  "percorso.correggi.teaser": "Is it in “{phase}” by mistake?",
  "percorso.correggi.open": "Correct the stage…",
  "percorso.correggi.where": "Which stage does it go back to?",
  "percorso.correggi.reason": "Why are you correcting it?",
  "percorso.correggi.reasonHelp": "Required: it stays in the history and in the activity log.",
  "percorso.correggi.preview": "What happens",
  "percorso.correggi.p.moves": "{key} goes back to “{to}”.",
  "percorso.correggi.p.requester": "The requester, {name}, gets a notice, like everyone who follows the request.",
  "percorso.correggi.p.followers": "Everyone who follows {key} gets a notice.",
  "percorso.correggi.introOpen":
    "Was the move to “{phase}” a mistake, for example a start made too early? You can move {key} back to a stage it has already been through. You can only go back, so no check is skipped.",
  "percorso.correggi.introLock":
    "To change a data item locked in “{phase}”, you move {key} back to “{to}”: there the item can be edited, then the request goes through the next stages again and is approved again. The move does not need to have been a mistake.",
  "percorso.correggi.introLockOther":
    "To change a data item locked in “{phase}”, you move {key} back to “{to}”: there the item can be edited, then {key} goes through the next stages again, approvals included. The move does not need to have been a mistake.",
  "percorso.correggi.reasonLock": "What are you changing, and why?",
  "percorso.correggi.p.workStays": "The work done in the meantime stays: only the stage changes.",
  "percorso.correggi.p.author": "{name}, who created {key}, gets a notice, like everyone who follows {key}.",
  "percorso.correggi.p.approvals": {
    one: "The pending approval is closed.",
    other: "The {count} pending approvals are closed.",
  },
  "percorso.correggi.p.noRules":
    "The entry rules of “{to}” do not run and the process does not change: no new version.",
  "percorso.correggi.p.history": "The history keeps: corrected by {name}, reason “{reason}”.",
  "percorso.correggi.p.reasonMissing": "…",
  "percorso.correggi.confirm": "Move back to “{to}”",
  "percorso.correggi.cancel": "Cancel",
  "percorso.correggi.done": "Done: {key} is now in “{to}”.",
} satisfies Translation<typeof it>;
