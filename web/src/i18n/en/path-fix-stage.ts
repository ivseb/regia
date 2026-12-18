// Traduzione inglese di it/path-fix-stage.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/path-fix-stage";

export default {
  "path.fix.title": "Correct the stage",
  "path.fix.intro":
    "Is “{phase}” a mistake? You can move {key} back to a stage it has already been through. You can only go back, so no check is skipped.",
  "path.fix.teaser": "Is it in “{phase}” by mistake?",
  "path.fix.open": "Correct the stage…",
  "path.fix.where": "Which stage does it go back to?",
  "path.fix.reason": "Why are you correcting it?",
  "path.fix.reasonHelp": "Required: it stays in the history and in the activity log.",
  "path.fix.preview": "What happens",
  "path.fix.p.moves": "{key} goes back to “{to}”.",
  "path.fix.p.requester": "The requester, {name}, gets a notice, like everyone who follows the request.",
  "path.fix.p.followers": "Everyone who follows {key} gets a notice.",
  "path.fix.introOpen":
    "Was the move to “{phase}” a mistake, for example a start made too early? You can move {key} back to a stage it has already been through. You can only go back, so no check is skipped.",
  "path.fix.introLock":
    "To change a data item locked in “{phase}”, you move {key} back to “{to}”: there the item can be edited, then the request goes through the next stages again and is approved again. The move does not need to have been a mistake.",
  "path.fix.introLockOther":
    "To change a data item locked in “{phase}”, you move {key} back to “{to}”: there the item can be edited, then {key} goes through the next stages again, approvals included. The move does not need to have been a mistake.",
  "path.fix.reasonLock": "What are you changing, and why?",
  "path.fix.p.workStays": "The work done in the meantime stays: only the stage changes.",
  "path.fix.p.author": "{name}, who created {key}, gets a notice, like everyone who follows {key}.",
  "path.fix.p.approvals": {
    one: "The pending approval is closed.",
    other: "The {count} pending approvals are closed.",
  },
  "path.fix.p.noRules": "The entry rules of “{to}” do not run and the process does not change: no new version.",
  "path.fix.p.history": "The history keeps: corrected by {name}, reason “{reason}”.",
  "path.fix.p.reasonMissing": "…",
  "path.fix.confirm": "Move back to “{to}”",
  "path.fix.cancel": "Cancel",
  "path.fix.done": "Done: {key} is now in “{to}”.",
} satisfies Translation<typeof it>;
