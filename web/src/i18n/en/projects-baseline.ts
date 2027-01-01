// Traduzione inglese di it/projects-baseline.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/projects-baseline";

export default {
  "projects.baseline.title": "Baseline and change requests",
  "projects.baseline.tolerance":
    "Tolerances: +{days} working days on a milestone or on the project end, +{pct}% on the budget. Beyond them, the change goes through a change request.",
  "projects.baseline.current": "Baseline no. {number} is in force, set on {date} by {who}.",
  "projects.baseline.none":
    "The plan has no baseline yet. Set it once the plan is approved: deviations are measured from there.",
  "projects.baseline.noteLabel": "Note (optional)",
  "projects.baseline.set": "Set the baseline",
  "projects.baseline.show": "Show baseline no. {number}",
  "projects.baseline.help":
    "The grey strip under each bar (the dashed diamond for a milestone) is baseline no. {number}.",
  "projects.baseline.markTitle": "Baseline: {from} to {to} · {shift}",
  "projects.baseline.onBaseline": "on track",
  "projects.baseline.shift": { one: "{sign}{count} d", other: "{sign}{count} d" },
  "projects.baseline.variance": { one: "{sign}{count} working day", other: "{sign}{count} working days" },
  "projects.baseline.variancePct": "({pct}% of the duration)",
  "projects.baseline.endOf": "End in baseline no. {number}: {date}",
  "projects.baseline.budgetVariance": "Forecast budget: {pct}% against the baseline",
  "projects.baseline.newItem": "new",
  "projects.baseline.phone": "baseline {dates}",
  "projects.baseline.overTolerance": "Milestones beyond tolerance",
  "projects.baseline.openPlan": "Go to the plan",
  "projects.baseline.changeRequests": "Project change requests",
  "projects.baseline.ask": "Open a change request",
  "projects.baseline.askHelp":
    "An approved change request becomes the new baseline. Use it for a change of scope, budget or dates that does not arise on its own.",
  "projects.baseline.askGo": "Send the change request",
  "projects.baseline.titleLabel": "Title (optional)",
  "projects.baseline.reasonLabel": "Reason for the change",
  "projects.baseline.submit": "Send for approval",
  "projects.baseline.withdraw": "Withdraw",
  "projects.baseline.blocked": "The approval did not start:",
  "projects.baseline.became": "Approved: it became baseline no. {number}.",
  "projects.baseline.projectEnd": "Project end",
  "projects.baseline.deviation": "baseline {from} → forecast {to}",
  "projects.baseline.status.draft": "To send",
  "projects.baseline.status.pending": "Awaiting approval",
  "projects.baseline.status.approved": "Approved",
  "projects.baseline.status.rejected": "Rejected",
  "projects.baseline.status.withdrawn": "Withdrawn",
  "projects.baseline.origin.tolerance": "raised by exceeding the tolerances",
  "projects.baseline.origin.manual": "opened by the PM",
  "projects.baseline.history": "Baseline history ({count})",
  "projects.baseline.number": "Baseline no. {number}",
  "projects.baseline.inForce": "in force",
  "projects.baseline.span": "{from} to {to}",
  "projects.baseline.by": "set on {date} by {who}",
  "projects.baseline.fromBudget": "took the approved budget, same plan",
  "projects.baseline.settings.title": "Baseline tolerances",
  "projects.baseline.settings.help":
    "When a plan change moves a milestone or the project end beyond the given days against the baseline, a change request to approve is raised on its own. The same happens when the forecast budget goes beyond the percentage, or when work packages and milestones are added or removed. A single project can have its own tolerances, from the «Plan» tab.",
  "projects.baseline.settings.days": "Working days on milestones and end",
  "projects.baseline.settings.budget": "Percentage on the budget",
} satisfies Translation<typeof it>;
