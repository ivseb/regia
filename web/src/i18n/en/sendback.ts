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
  "sendback.action.close": "Close and return the uncommitted budget",
  "sendback.action.hint":
    '"Send back to the request" tells the business it cannot be done this way: the request moves to "{phase}" and the project stays as it is, waiting for the business\'s decision.',
  "sendback.waiting.title": "Waiting for the business's decision",
  "sendback.waiting.text":
    "Request {request} went back to the business on {day} by {who}. The project stays as it is until the business decides.",
  "sendback.waiting.adminHint":
    "The business decides on closing from the portal. An administrator can close it by office, with a reason.",
  "sendback.returned": "Uncommitted budget returned: {amount} on {day}",
  "sendback.status.open": "{request}: waiting for the business's decision",
  "sendback.status.proceed": "{request}: the business decided to go on",
  "sendback.status.variation": "{request}: the business asked for a variation",
  "sendback.status.closed": "{request}: the business closed it",
  "sendback.history.reason": "Reason: {reason}",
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
  "sendback.close.title": "Close and return the uncommitted budget",
  "sendback.close.intro":
    "The project is cancelled and whatever is not committed yet goes back to whoever allocated it. If the request has no other projects in progress, it is closed too. Before confirming you see how much and to whom.",
  "sendback.close.waiting":
    "The request is waiting for the business's decision: the business decides on closing from the portal.",
  "sendback.close.waitingAdmin":
    "The request is waiting for the business's decision. Closing by office overrides it: it stays in the history, with your reason.",
  "sendback.close.total": "{amount} goes back",
  "sendback.close.target": "{amount} to {target} ({period})",
  "sendback.close.col.node": "Allocation",
  "sendback.close.col.allocated": "Allocated",
  "sendback.close.col.used": "Already committed",
  "sendback.close.col.returns": "Goes back",
  "sendback.close.committedNote":
    '"Already committed" is what was ordered or spent (the larger of the two): it does not go back.',
  "sendback.close.nothing": "There is no budget to return: nothing was allocated, or it is all committed already.",
  "sendback.close.unlink": {
    one: "{count} budget is unlinked from the allocation.",
    other: "{count} budgets are unlinked from the allocations.",
  },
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
  "sendback.portal.decided.variation": "A variation was requested ({who}, {day}): the request went back to approval.",
  "sendback.portal.decided.closed": "The business chose to close ({who}, {day}).",
  "sendback.portal.choose": "How do you want to go on?",
  "sendback.portal.choice.proceed": "Go on with an alternative",
  "sendback.portal.choice.variation": "Ask for a variation",
  "sendback.portal.choice.close": "Close the request",
  "sendback.portal.choiceHint.proceed":
    "The request goes back where it was and the project continues. If scope, time or cost change, the project manager opens the change request.",
  "sendback.portal.choiceHint.variation":
    "More budget or more time is needed: the request goes back to approval with the variation.",
  "sendback.portal.choiceHint.close":
    "The project is cancelled and the budget not yet committed goes back to whoever allocated it. The request is closed, unless it has other projects in progress.",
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
} satisfies Source;
