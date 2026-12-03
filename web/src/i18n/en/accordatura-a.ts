import type { Translation } from "../types";
import type it from "../it/accordatura-a";

export default {
  "accordatura.a.canDo": "Your turn: you can «{step}».",
  "accordatura.a.canAdvance": "Your turn: you can move the request on to the «{phase}» phase.",
  "accordatura.a.canUnblock": "Your turn: something is still missing before moving on, you will find it at the top under the buttons.",
  "accordatura.a.goTop": "Go to the buttons",
  "accordatura.a.closed": "It is closed: reopen it to edit it.",
  "accordatura.a.assigneeInstead": "Assignee: {name}. Change it in the Work panel.",
  "accordatura.a.emptyLine": "Nothing to report on: {what}.",
  "accordatura.a.empty.reviews": "open reviews",
  "accordatura.a.empty.requirements": "requirements",
  "accordatura.a.empty.risks": "linked risks",
} satisfies Translation<typeof it>;
