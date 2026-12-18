// Return to the request ("not feasible like this") and closing with refund of the uncommitted budget:
// project page, portal and demand setting.
import type { Source } from "../types";

export default {
  "ritorno.title": "Request and budget",
  "ritorno.reason": "Reason",
  "ritorno.days": { one: "{count} day", other: "{count} days" },
  "ritorno.notConfigured":
    "Returning to the request is not set up yet: an administrator chooses, in the portal settings, the phase the request goes back to for the business.",
  "ritorno.noOpenRequest": "The project has no open request to go back to.",
  "ritorno.proposal.project": 'The project review closed with outcome "{outcome}": can it not be done this way?',
  "ritorno.proposal.wp": 'A work package review closed with outcome "{outcome}": can it not be done this way?',
  "ritorno.proposal.negative": "unfavourable",
  "ritorno.action.fromReview": "Send back to the request",
  "ritorno.action.open": "Send back to the request",
  "ritorno.action.others": "Other actions",
  "ritorno.action.close": "Close and return the uncommitted budget",
  "ritorno.action.hint":
    '"Send back to the request" tells the business it cannot be done this way: the request moves to "{phase}" and the project stays as it is, waiting for the business\'s decision.',
  "ritorno.waiting.title": "Waiting for the business's decision",
  "ritorno.waiting.text":
    "Request {request} went back to the business on {day} by {who}. The project stays as it is until the business decides.",
  "ritorno.waiting.adminHint":
    "The business decides on closing from the portal. An administrator can close it by office, with a reason.",
  "ritorno.returned": "Uncommitted budget returned: {amount} on {day}",
  "ritorno.status.open": "{request}: waiting for the business's decision",
  "ritorno.status.proceed": "{request}: the business decided to go on",
  "ritorno.status.variation": "{request}: the business asked for a variation",
  "ritorno.status.closed": "{request}: the business closed it",
  "ritorno.history.reason": "Reason: {reason}",
  "ritorno.history.note": "{who}: {note}",
  "ritorno.form.title": "Send back to the request",
  "ritorno.form.intro":
    'Tell the business why it cannot be done this way and what other routes you see. The request moves to "{phase}" and the business decides from the portal.',
  "ritorno.form.request": "Request",
  "ritorno.form.review": "Review it comes from",
  "ritorno.form.noReview": "None in particular",
  "ritorno.form.reason": "Why it cannot be done this way",
  "ritorno.form.constraints": "Constraints (optional)",
  "ritorno.form.alternatives": "Alternatives",
  "ritorno.form.alternativesHint": "One per row. Cost and time are optional.",
  "ritorno.form.altText": "Alternative {n}",
  "ritorno.form.altPlaceholder": "For example: delivery in two releases",
  "ritorno.form.cost": "Cost (€)",
  "ritorno.form.time": "Days",
  "ritorno.form.removeAlt": "Remove alternative {n}",
  "ritorno.form.addAlt": "Add an alternative",
  "ritorno.form.submit": "Send back to the request",
  "ritorno.form.cancel": "Cancel",
  "ritorno.close.title": "Close and return the uncommitted budget",
  "ritorno.close.intro":
    "The project is cancelled, the request is closed and whatever is not committed yet goes back to whoever allocated it. Before confirming you see how much and to whom.",
  "ritorno.close.waiting":
    "The request is waiting for the business's decision: the business decides on closing from the portal.",
  "ritorno.close.waitingAdmin":
    "The request is waiting for the business's decision. Closing by office overrides it: it stays in the history, with your reason.",
  "ritorno.close.total": "{amount} goes back",
  "ritorno.close.target": "{amount} to {target} ({period})",
  "ritorno.close.col.node": "Allocation",
  "ritorno.close.col.allocated": "Allocated",
  "ritorno.close.col.used": "Already committed",
  "ritorno.close.col.returns": "Goes back",
  "ritorno.close.committedNote":
    '"Already committed" is what was ordered or spent (the larger of the two): it does not go back.',
  "ritorno.close.nothing": "There is nothing to return: everything allocated is already committed.",
  "ritorno.close.unlink": {
    one: "{count} budget is unlinked from the allocation.",
    other: "{count} budgets are unlinked from the allocations.",
  },
  "ritorno.close.requests": "The request is closed too: {keys}.",
  "ritorno.close.reason": "Why it is closed",
  "ritorno.close.confirm": "Close and return",
  "ritorno.portal.title": "It cannot be done this way: it is up to you",
  "ritorno.portal.intro":
    'The people working on project "{project}" said the request cannot be delivered as planned. Read why and choose how to go on.',
  "ritorno.portal.outcome": "Outcome",
  "ritorno.portal.notFeasible": "Not feasible like this",
  "ritorno.portal.review": "Review",
  "ritorno.portal.constraints": "Constraints",
  "ritorno.portal.readOnly": "The decision belongs to whoever opened the request or to the sponsor.",
  "ritorno.portal.decided.proceed": "You decided to go on with an alternative ({who}, {day}).",
  "ritorno.portal.decided.variation": "A variation was requested ({who}, {day}): the request went back to approval.",
  "ritorno.portal.decided.closed": "The request was closed ({who}, {day}).",
  "ritorno.portal.choose": "How do you want to go on?",
  "ritorno.portal.choice.proceed": "Go on with an alternative",
  "ritorno.portal.choice.variation": "Ask for a variation",
  "ritorno.portal.choice.close": "Close the request",
  "ritorno.portal.choiceHint.proceed":
    "The request goes back where it was and the project continues. If scope, time or cost change, the project manager opens the change request.",
  "ritorno.portal.choiceHint.variation":
    "More budget or more time is needed: the request goes back to approval with the variation.",
  "ritorno.portal.choiceHint.close":
    "The project is cancelled, the request is closed and the budget not yet committed goes back to whoever allocated it.",
  "ritorno.portal.alternatives": "With which alternative?",
  "ritorno.portal.extraBudget": "Extra budget (€)",
  "ritorno.portal.extraDays": "Extra days",
  "ritorno.portal.note": "A note (optional)",
  "ritorno.portal.noteRequired": "Why you decide this (required)",
  "ritorno.portal.byAdmin":
    "You are deciding by office in place of the business: the decision stays in the history with your reason.",
  "ritorno.portal.submit": "Confirm the decision",
  "ritorno.settings.title": 'When the project says "it cannot be done this way"',
  "ritorno.settings.intro":
    "Phase of the request's process the request goes back to for the business, which decides from the portal whether to go on, ask for a variation or close.",
  "ritorno.settings.phase": "Return phase",
  "ritorno.settings.default": 'The starting one ("Da ridecidere", if the process has it)',
  "ritorno.settings.effective": 'Today the request goes back to "{phase}".',
  "ritorno.settings.notConfigured":
    'Not set up: this organisation\'s process has no "Da ridecidere" phase. Choose a phase.',
  "ritorno.settings.transitions":
    "The process must allow, as system transitions, the move from the phase the request is in and the way back to the phases it restarts from.",
  "ritorno.settings.save": "Save",
} satisfies Source;
