// Traduzione inglese di it/askWithdrawal.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/askWithdrawal";

export default {
  "askWithdrawal.title": "Withdrawing or changing the request",
  "askWithdrawal.teaser": "{who} is handling it now. Do you want to withdraw it or change something?",
  "askWithdrawal.open": "Ask to withdraw or change it…",
  "askWithdrawal.what": "What are you asking for?",
  "askWithdrawal.withdraw": "To withdraw it: it is no longer needed",
  "askWithdrawal.change": "To change it: it is sent back to you as a draft",
  "askWithdrawal.why": "Why?",
  "askWithdrawal.nextWithdraw":
    "Your question goes in the request comments and {who} gets a mention. If they agree, they withdraw it: the request moves to “Withdrawn” with your reason.",
  "askWithdrawal.nextChange":
    "Your question goes in the request comments and {who} gets a mention. If they agree, they send it back to you as a draft and you change it.",
  "askWithdrawal.send": "Send the question",
  "askWithdrawal.cancel": "Cancel",
  "askWithdrawal.dm": "the demand manager",
  "askWithdrawal.bodyWithdraw": "I am asking to withdraw the request.",
  "askWithdrawal.bodyChange": "I am asking to change the request: please send it back to me as a draft.",
  "askWithdrawal.done":
    "Done: your question is in the comments. {who} decides; you will get a notice when the request changes stage.",
} satisfies Translation<typeof it>;
