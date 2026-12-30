import type it from "../it/discovery-request";
import type { Translation } from "../types";
export default {
  "discovery.request.intro":
    "This is the request about to be created. Check the data, read the text again and create it.",
  "discovery.request.facts": "The data",
  "discovery.request.factsHint": {
    zero: "Nothing is missing.",
    one: "One item is missing. If you don’t know it, leave it empty: it can be completed later.",
    other: "{count} items are missing. Leave empty the ones you don’t know: they can be completed later.",
  },
  "discovery.request.reading": "Regia is reading the document to suggest the data. You can start filling in meanwhile.",
  "discovery.request.noProposals": "No suggestions arrived: fill in what you know.",
  "discovery.request.missing": "missing",
  "discovery.request.proposed": "suggested by AI",
  "discovery.request.later": "To be set",
  "discovery.request.unitHelp": "The department with the need.",
  "discovery.request.sponsorHelp":
    "Who backs it when the budget is decided. Usually a manager, not the person opening the request.",
  "discovery.request.driverHelp": "Why the company should do it.",
  "discovery.request.desiredHelp": "A rough date is enough.",
  "discovery.request.estimateHelp": "In euros, an order of magnitude. Someone who knows the work checks it later.",
  "discovery.request.low": "Lowest estimate, in euro",
  "discovery.request.high": "Highest estimate, in euro",
  "discovery.request.from": "from",
  "discovery.request.to": "to",
  "discovery.request.found": "The document mentions {amount}. {reason}",
  "discovery.request.useAmount": "Use it as the estimate",
  "discovery.request.more": { one: "One more item, optional", other: "{count} more items, optional" },
  "discovery.request.texts": "The text",
  "discovery.request.correctPaper": "Correct it in the document",
  "discovery.request.correct": "Correct the text",
  "discovery.request.send": "Who sees it, and sending",
  "discovery.request.private": "Confidential request",
  "discovery.request.privateHint":
    "Only the people working on it and administrators see it. If you leave it unticked, anyone who can read requests sees it.",
  "discovery.request.consent": "I have read the data and the text again",
  "discovery.request.consentHint": "The request gets what you read here. Notes and meetings stay in the Discovery.",
  "discovery.request.create": "Create the request",
  "discovery.request.count": {
    zero: "Nothing is missing.",
    one: "One item is missing: you can create it anyway.",
    other: "{count} items are missing: you can create it anyway.",
  },
  "discovery.request.after":
    "It starts in the first phase, not submitted yet: open it, complete it and move it forward from there.",
} satisfies Translation<typeof it>;
