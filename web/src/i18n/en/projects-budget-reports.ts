// Traduzione inglese di it/projects-budget-reports.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/projects-budget-reports";

export default {
  "projects.contesto.costi": "Project total {key}",
  "projects.contesto.richiesta": "Request {key} and its impacts only",
  "projects.contesto.counted": "Includes linked requests and work from each area. Each cost is counted once.",
  "projects.contesto.resto": "Of which {amount} is outside this request",
  "projects.contesto.stima":
    "Impacts describe the scope and initial estimates. Manage dates and progress in the project work packages.",
  "projects.contesto.open": "Open the plan for {key}",
  "projects.contesto.parte": "Work package {key}",
  "projects.contesto.iniziale": "Initial estimates by area",
  "projects.overview.reason.scope_changed": "Items added or removed compared with the baseline",

  "projects.passo5.budget.title": "Budget and costs",
  "projects.passo5.budget.none":
    "No budget and no costs yet. The project budget is created in Finance with the project key; the budgets of the merged requests count too.",
  "projects.passo5.budget.openFinance": "Open in Finance",
  "projects.passo5.budget.approved": "Planned (approved)",
  "projects.passo5.budget.pending": "{amount} awaiting approval",
  "projects.passo5.budget.committed": "Committed",
  "projects.passo5.budget.spent": "Spent",
  "projects.passo5.budget.consumption": "{pct}% of planned",
  "projects.passo5.budget.overrun": "Spent and committed exceed the plan by {amount} ({pct}% of planned).",
  "projects.passo5.budget.forecast": "Forecast at completion",
  "projects.passo5.budget.versions": "Budget versions of the project and its requests",
  "projects.passo5.budget.version": "Budget {year} · {version}",
  "projects.passo5.budget.ofApproved": "of {amount}",

  "projects.passo5.scope.title": "Scope changed from the baseline",
  "projects.passo5.scope.added": "added after the baseline",
  "projects.passo5.scope.removed": "removed from the baseline",

  "projects.passo5.cr.budget": "Project budget",
  "projects.passo5.cr.budgetPct": "{pct}% on the baseline",
  "projects.passo5.cr.pendingHelp":
    "Waiting for a decision. If it is no longer needed you can withdraw it: the current baseline stays.",
  "projects.passo5.cr.withdrawPending": "Withdraw the change request",
  "projects.passo5.cr.withdrawConfirm":
    "Withdraw the change request? The approvers will no longer find it among their approvals.",

  "projects.passo5.tol.title": "Project tolerances",
  "projects.passo5.tol.tenant": "The project uses the organisation's tolerances.",
  "projects.passo5.tol.own": "The project has its own tolerances.",
  "projects.passo5.tol.edit": "Change the project tolerances",
  "projects.passo5.tol.help":
    "They apply to this project only. Leave a field empty to use the organisation's value. The PMO, the sponsor and portfolio governance can change them.",
  "projects.passo5.tol.inherit": "organisation's",
  "projects.passo5.tol.save": "Save tolerances",

  "projects.passo5.report.title": "Status reports",
  "projects.passo5.report.none": "No status report sent.",
  "projects.passo5.report.draft": "A draft is in progress.",
  "projects.passo5.report.next": "Next report due by {date}",
  "projects.passo5.report.seen": "seen by the sponsor",
  "projects.passo5.report.unseen": "not seen yet",
  "projects.passo5.report.write": "Write the status report",
  "projects.passo5.report.open": "Read the status reports",
  "projects.passo5.report.reminder":
    "The reminder arrives {days} days before the due date while the project is in progress.",
  "projects.passo5.report.workPackages": "Work packages closed",
  "projects.passo5.report.milestones": "milestones reached {done} of {total}",
  "projects.passo5.report.variance": {
    one: "baseline no. {number}: {sign}{count} working day",
    other: "baseline no. {number}: {sign}{count} working days",
  },
  "projects.passo5.report.noBaseline": "no baseline",
  "projects.passo5.report.budgetHidden": "not visible for your role",
  "projects.passo5.report.late": { one: "{count} working day late", other: "{count} working days late" },
  "projects.passo5.report.overTolerance": {
    one: "+{count} day on the baseline, beyond tolerance",
    other: "+{count} days on the baseline, beyond tolerance",
  },
  "projects.passo5.report.risk": "Risk",
  "projects.passo5.report.blocked": { one: "{count} item blocked", other: "{count} items blocked" },
  "projects.passo5.report.claims": {
    one: "{count} progress claim to accept",
    other: "{count} progress claims to accept",
  },
  "projects.passo5.report.conflicts": {
    one: "{count} conflict with other projects",
    other: "{count} conflicts with other projects",
  },
  "projects.passo5.report.changes": {
    one: "{count} change request in progress",
    other: "{count} change requests in progress",
  },
  "projects.passo5.report.roles": "missing roles: {roles}",

  "projects.passo5.incoming.title": "Coming from projects",
  "projects.passo5.incoming.window": "Next",
  "projects.passo5.incoming.weeks": { one: "{count} week", other: "{count} weeks" },
  "projects.passo5.incoming.help":
    "The work projects have planned on the team: {name} and activities, before they reach the board.",
  "projects.passo5.incoming.wp": "work packages",
  "projects.passo5.incoming.none": "No project work planned on the team in these weeks.",
  "projects.passo5.incoming.proposed": { one: "{count} to accept", other: "{count} to accept" },
  "projects.passo5.incoming.toAccept": "to accept",
  "projects.passo5.incoming.effort": { one: "{count} day estimated", other: "{count} days estimated" },
  "projects.passo5.incoming.project": "Project",
  "projects.passo5.incoming.onBoard": "On the board:",
  "projects.passo5.incoming.restricted": {
    one: "{count} item you cannot read",
    other: "{count} items you cannot read",
  },
} satisfies Translation<typeof it>;
