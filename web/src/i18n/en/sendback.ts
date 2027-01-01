// Traduzione inglese di it/sendback.ts: le note sui testi stanno lì.
import type { Source } from "../types";

export default {
  "sendback.title": "Request and budget",
  "sendback.reason": "Reason",
  "sendback.days": { one: "{count} day", other: "{count} days" },
  "sendback.notConfigured":
    "Returning to the request is not set up yet: an administrator chooses, in the portal settings, the phase the request goes back to for the business.",
  "sendback.noOpenRequest": "The project has no open request to go back to.",
  "sendback.proposal.project": 'The project review closed with outcome "{outcome}": can it not be done this way?',
  "sendback.proposal.wp": 'A work package review closed with outcome "{outcome}": can it not be done this way?',
  "sendback.proposal.negative": "unfavourable",
  "sendback.action.fromReview": "Send back to the request",
  "sendback.action.open": "Send back to the request",
  "sendback.action.others": "Other actions",
  "sendback.action.close": "Close the project and free its money",
  "sendback.action.hint":
    '"Send back to the request" tells the business it cannot be done this way: the request moves to "{phase}" and the project stays as it is, waiting for the business\'s decision.',
  "sendback.waiting.title": "Waiting for the business's decision",
  "sendback.waiting.text":
    "Request {request} went back to the business on {day} by {who}. The project stays as it is until the business decides.",
  "sendback.waiting.adminHint":
    "The business decides on closing from the portal. An administrator can close it by office, with a reason.",
  "sendback.returned": "Unused money returned: {amount} on {day}",
  "sendback.status.open": "{request}: waiting for the business's decision",
  "sendback.status.proceed": "{request}: the business decided to go on",
  "sendback.status.variation": "{request}: the business asked for more money or more time",
  "sendback.status.closed": "{request}: the business closed it",
  "sendback.history.reason": "Reason: {reason}",
  "sendback.history.chosen": "Chosen option: {text}",
  "sendback.history.note": "{who}: {note}",
  "sendback.form.title": "Send back to the request",
  "sendback.form.intro":
    'Tell the business why it cannot be done this way and what other routes you see. The request moves to "{phase}" and the business decides from the portal.',
  "sendback.form.request": "Request",
  "sendback.form.review": "Review it comes from",
  "sendback.form.noReview": "None in particular",
  "sendback.form.reason": "Why it cannot be done this way",
  "sendback.form.constraints": "Constraints (optional)",
  "sendback.form.alternatives": "Alternatives",
  "sendback.form.alternativesHint": "One per row. Cost and time are optional.",
  "sendback.form.altText": "Alternative {n}",
  "sendback.form.altPlaceholder": "For example: delivery in two releases",
  "sendback.form.cost": "Cost (€)",
  "sendback.form.time": "Days",
  "sendback.form.removeAlt": "Remove alternative {n}",
  "sendback.form.addAlt": "Add an alternative",
  "sendback.form.submit": "Send back to the request",
  "sendback.form.cancel": "Cancel",
  "sendback.close.title": "Close the project and free its money",
  "sendback.close.intro":
    "The project is cancelled and the money not yet ordered or spent goes back to whoever gave it. If the request has no other projects in progress, it is closed too. Before confirming you see how much and to whom.",
  "sendback.close.waiting":
    "The request is waiting for the business's decision: the business decides on closing from the portal.",
  "sendback.close.waitingAdmin":
    "The request is waiting for the business's decision. Closing by office overrides it: it stays in the history, with your reason.",
  "sendback.close.total": "{amount} goes back",
  "sendback.close.target": "{amount} to {target} ({period})",
  "sendback.close.col.node": "What for",
  "sendback.close.col.allocated": "Budget",
  "sendback.close.col.used": "Already ordered or spent",
  "sendback.close.col.returns": "Goes back",
  "sendback.close.nothing":
    "No area gets money back: the budget does not come from an area, or it is all ordered or spent already.",
  "sendback.close.skipped.closing": "The period {period} is closing: nothing goes back there.",
  "sendback.close.skipped.closed": "The period {period} is closed: nothing goes back there.",
  "sendback.close.requests": "The request is closed too: {keys}.",
  "sendback.close.requestsStay": "The request stays open, because it has other projects in progress: {keys}.",
  "sendback.close.reason": "Why it is closed",
  "sendback.close.confirm": "Close and return",
  "sendback.portal.title": "It cannot be done this way: it is up to you",
  "sendback.portal.intro":
    'The people working on project "{project}" said the request cannot be delivered as planned. Read why and choose how to go on.',
  "sendback.portal.outcome": "Outcome",
  "sendback.portal.notFeasible": "Not feasible like this",
  "sendback.portal.review": "Review",
  "sendback.portal.constraints": "Constraints",
  "sendback.portal.readOnly": "The decision belongs to whoever opened the request or to the sponsor.",
  "sendback.portal.decided.proceed": "You decided to go on with an alternative ({who}, {day}).",
  "sendback.portal.decided.variation": "{who} asked for more money or more time ({day}).",
  "sendback.portal.decided.closed": "The business chose to close ({who}, {day}).",
  "sendback.portal.choose": "How do you want to go on?",
  "sendback.portal.choice.proceed": "Go on with an alternative",
  "sendback.portal.choice.variation": "Ask for more money or more time",
  "sendback.portal.choice.close": "Close the request",
  "sendback.portal.choiceHint.proceed":
    "The request goes back where it was and the project continues. If scope, time or cost change, the project manager opens the change request.",
  "sendback.portal.choiceHint.variation":
    "The extra money goes for signature to whoever approves the budgets; meanwhile the project goes on with what it has. The project lead puts the extra days in the plan.",
  "sendback.portal.choiceHint.close":
    "The project is cancelled and the money not used yet goes back to the area that gave it. The request is closed, unless it has other projects in progress.",
  "sendback.portal.alternatives": "With which alternative?",
  "sendback.portal.extraBudget": "Extra budget (€)",
  "sendback.portal.extraDays": "Extra days",
  "sendback.portal.note": "A note (optional)",
  "sendback.portal.noteRequired": "Why you decide this (required)",
  "sendback.portal.byAdmin":
    "You are deciding by office in place of the business: the decision stays in the history with your reason.",
  "sendback.portal.submit": "Confirm the decision",
  "sendback.settings.title": 'When the project says "it cannot be done this way"',
  "sendback.settings.intro":
    "Phase of the request's process the request goes back to for the business, which decides from the portal whether to go on, ask for a variation or close.",
  "sendback.settings.phase": "Return phase",
  "sendback.settings.default": 'The starting one ("Da ridecidere", if the process has it)',
  "sendback.settings.effective": 'Today the request goes back to "{phase}".',
  "sendback.settings.notConfigured":
    'Not set up: this organisation\'s process has no "Da ridecidere" phase. Choose a phase.',
  "sendback.settings.transitions":
    "The process must allow, as system transitions, the move from the phase the request is in and the way back to the phases it restarts from.",
  "sendback.settings.save": "Save",
  "sendback.action.propose": "Propose to close the project",
  "sendback.action.proposeHint": "The business decides whether to close: your proposal goes to {who}, with the reason.",
  "sendback.action.why.setting":
    "In this organization the project lead closes the project, without the business's yes.",
  "sendback.action.why.no_request":
    "The project has no open request: it is closed from here, without the business's yes.",
  "sendback.action.why.nobody": "Nobody decides for the business on this request: the project is closed from here.",
  "sendback.action.why.decider": "You decide for the business on this request: you can close right away.",
  "sendback.action.why.finance": "You manage the budgets: you can close right away.",
  "sendback.action.why.admin": "The business usually decides. An administrator can close right away, with the reason.",
  "sendback.waiting.closeTitle": "The business has to say whether to close the project",
  "sendback.waiting.closeText":
    "{who} proposed to close it on {day}. The project stays as it is until the business decides, from request {request} in the portal.",
  "sendback.held.title": "The project is canceled, but its money is still held on {request}",
  "sendback.held.text": "Nobody else can use it while the request stays open.",
  "sendback.held.action": "Free the request's money",
  "sendback.held.intro":
    "The request is closed and the money not yet ordered or spent goes back to whoever gave it. Before confirming you see how much and to whom.",
  "sendback.held.confirm": "Close the request and free the money",
  "sendback.propose.intro":
    "The project does not close now: the proposal, with your reason, goes to {who} and the decision is made from the portal. With a yes, the project is canceled and the money not yet ordered or spent goes back to whoever gave it.",
  "sendback.propose.confirm": "Send the proposal",
  "sendback.portal.closeTitle": "Close the project? It is up to you",
  "sendback.portal.closeIntro": 'The lead of project "{project}" proposes to close it. Read the reason and choose.',
  "sendback.portal.closeOutcome": "Proposes to close the project",
  "sendback.portal.choice.goOn": "Go on anyway",
  "sendback.portal.choiceHint.goOn": "The project goes on with the money and time it has now.",
  "sendback.portal.choice.keep": "Keep the request open",
  "sendback.portal.choiceHint.keep":
    "The project is already canceled. The request stays open with its money, for another project.",
  "sendback.portal.decided.goOn": "{who} decided to go on ({day}).",
  "sendback.settings.closes.title": "Who decides to close a project",
  "sendback.settings.closes.check": "The business decides",
  "sendback.settings.closes.help":
    "The project lead proposes it with a reason, and whoever opened the request or the sponsor confirms from the portal. If you clear the box, the project lead closes alone. Whoever manages the budgets and administrators can always close.",
  "sendback.settings.closes.saved": "Saved.",
} satisfies Source;
