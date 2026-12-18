// "Ask to withdraw or change" for the requester, once work has started (web/src/pages/AskWithdrawal.tsx).
import type { Translation } from "../types";
import type it from "../it/chiediRitiro";

export default {
  "chiediRitiro.title": "Withdrawing or changing the request",
  "chiediRitiro.teaser": "{who} is handling it now. Do you want to withdraw it or change something?",
  "chiediRitiro.open": "Ask to withdraw or change it…",
  "chiediRitiro.what": "What are you asking for?",
  "chiediRitiro.withdraw": "To withdraw it: it is no longer needed",
  "chiediRitiro.change": "To change it: it is sent back to you as a draft",
  "chiediRitiro.why": "Why?",
  "chiediRitiro.nextWithdraw":
    "Your question goes in the request comments and {who} gets a mention. If they agree, they withdraw it: the request moves to “Withdrawn” with your reason.",
  "chiediRitiro.nextChange":
    "Your question goes in the request comments and {who} gets a mention. If they agree, they send it back to you as a draft and you change it.",
  "chiediRitiro.send": "Send the question",
  "chiediRitiro.cancel": "Cancel",
  "chiediRitiro.dm": "the demand manager",
  "chiediRitiro.bodyWithdraw": "I am asking to withdraw the request.",
  "chiediRitiro.bodyChange": "I am asking to change the request: please send it back to me as a draft.",
  "chiediRitiro.done":
    "Done: your question is in the comments. {who} decides; you will get a notice when the request changes stage.",
} satisfies Translation<typeof it>;
