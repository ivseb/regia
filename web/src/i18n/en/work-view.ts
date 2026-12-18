// Traduzione inglese di it/work-view.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/work-view";

export default {
  "work.vista.finished": "I'm done: {label}",
  "work.vista.whoReviews": "Reviewed by: {who}",
  "work.vista.whoReviewsWhoCan": "Whoever is allowed to close it or send it back reviews it.",
  "work.vista.altro": "More",
  "work.vista.otherLabel": "More: other actions on this work",
  "work.vista.inviata": 'Moved to "{phase}". Reviewed by: {who}.',
  "work.vista.sentNone": 'Moved to "{phase}". Whoever can close it or send it back will review it.',
  "work.vista.hoursTitle": "Hours on this work",
  "work.vista.recordHours": "Log hours",
  "work.vista.hoursCancel": "Cancel",
  "work.vista.hoursSaved": "Hours logged.",
  "work.vista.hoursTotal": "Hours logged: {time}",
  "work.vista.hoursNone": "No hours logged",
  "work.vista.inviteCriteria": "No criteria written yet. Write how we know the story is done: click below.",
  "work.vista.emptyCriteria": "No criteria written.",
} satisfies Translation<typeof it>;
