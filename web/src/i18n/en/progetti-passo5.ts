import type { Translation } from "../types";
import type it from "../it/progetti-passo5";

export default {
  "progetti.contesto.costi": "Project total {key}",
  "progetti.contesto.richiesta": "Request {key} and its impacts only",
  "progetti.contesto.contati": "Includes linked requests and work from each area. Each cost is counted once.",
  "progetti.contesto.resto": "Of which {amount} is outside this request",
  "progetti.contesto.stima":
    "Impacts describe the scope and initial estimates. Manage dates and progress in the project work packages.",
  "progetti.contesto.apri": "Open the plan for {key}",
  "progetti.contesto.parte": "Work package {key}",
  "progetti.contesto.iniziale": "Initial estimates by area",
  "progetti.overview.reason.scope_changed": "Items added or removed compared with the baseline",

  "progetti.passo5.budget.title": "Budget and costs",
  "progetti.passo5.budget.none":
    "No budget and no costs yet. The project budget is created in Finance with the project key; the budgets of the merged requests count too.",
  "progetti.passo5.budget.openFinance": "Open in Finance",
  "progetti.passo5.budget.approved": "Planned (approved)",
  "progetti.passo5.budget.pending": "{amount} awaiting approval",
  "progetti.passo5.budget.committed": "Committed",
  "progetti.passo5.budget.spent": "Spent",
  "progetti.passo5.budget.consumption": "{pct}% of planned",
  "progetti.passo5.budget.overrun": "Spent and committed exceed the plan by {amount} ({pct}% of planned).",
  "progetti.passo5.budget.forecast": "Forecast at completion",
  "progetti.passo5.budget.versions": "Budget versions of the project and its requests",
  "progetti.passo5.budget.version": "Budget {year} · {version}",
  "progetti.passo5.budget.ofApproved": "of {amount}",

  "progetti.passo5.scope.title": "Scope changed from the baseline",
  "progetti.passo5.scope.added": "added after the baseline",
  "progetti.passo5.scope.removed": "removed from the baseline",

  "progetti.passo5.cr.budget": "Project budget",
  "progetti.passo5.cr.budgetPct": "{pct}% on the baseline",
  "progetti.passo5.cr.pendingHelp":
    "Waiting for a decision. If it is no longer needed you can withdraw it: the current baseline stays.",
  "progetti.passo5.cr.withdrawPending": "Withdraw the change request",
  "progetti.passo5.cr.withdrawConfirm":
    "Withdraw the change request? The approvers will no longer find it among their approvals.",

  "progetti.passo5.tol.title": "Project tolerances",
  "progetti.passo5.tol.tenant": "The project uses the organisation's tolerances.",
  "progetti.passo5.tol.own": "The project has its own tolerances.",
  "progetti.passo5.tol.edit": "Change the project tolerances",
  "progetti.passo5.tol.help":
    "They apply to this project only. Leave a field empty to use the organisation's value. The PMO, the sponsor and portfolio governance can change them.",
  "progetti.passo5.tol.inherit": "organisation's",
  "progetti.passo5.tol.save": "Save tolerances",

  "progetti.passo5.report.title": "Status reports",
  "progetti.passo5.report.none": "No status report sent.",
  "progetti.passo5.report.draft": "A draft is in progress.",
  "progetti.passo5.report.next": "Next report due by {date}",
  "progetti.passo5.report.seen": "seen by the sponsor",
  "progetti.passo5.report.unseen": "not seen yet",
  "progetti.passo5.report.write": "Write the status report",
  "progetti.passo5.report.open": "Read the status reports",
  "progetti.passo5.report.reminder":
    "The reminder arrives {days} days before the due date while the project is in progress.",
  "progetti.passo5.report.workPackages": "Work packages closed",
  "progetti.passo5.report.milestones": "milestones reached {done} of {total}",
  "progetti.passo5.report.variance": {
    one: "baseline no. {number}: {sign}{count} working day",
    other: "baseline no. {number}: {sign}{count} working days",
  },
  "progetti.passo5.report.noBaseline": "no baseline",
  "progetti.passo5.report.budgetHidden": "not visible for your role",
  "progetti.passo5.report.late": { one: "{count} working day late", other: "{count} working days late" },
  "progetti.passo5.report.overTolerance": {
    one: "+{count} day on the baseline, beyond tolerance",
    other: "+{count} days on the baseline, beyond tolerance",
  },
  "progetti.passo5.report.risk": "Risk",
  "progetti.passo5.report.blocked": { one: "{count} item blocked", other: "{count} items blocked" },
  "progetti.passo5.report.claims": {
    one: "{count} progress claim to accept",
    other: "{count} progress claims to accept",
  },
  "progetti.passo5.report.conflicts": {
    one: "{count} conflict with other projects",
    other: "{count} conflicts with other projects",
  },
  "progetti.passo5.report.changes": {
    one: "{count} change request in progress",
    other: "{count} change requests in progress",
  },
  "progetti.passo5.report.roles": "missing roles: {roles}",

  "progetti.passo5.incoming.title": "Coming from projects",
  "progetti.passo5.incoming.window": "Next",
  "progetti.passo5.incoming.weeks": { one: "{count} week", other: "{count} weeks" },
  "progetti.passo5.incoming.help":
    "The work projects have planned on the team: {name} and activities, before they reach the board.",
  "progetti.passo5.incoming.wp": "work packages",
  "progetti.passo5.incoming.none": "No project work planned on the team in these weeks.",
  "progetti.passo5.incoming.proposed": { one: "{count} to accept", other: "{count} to accept" },
  "progetti.passo5.incoming.toAccept": "to accept",
  "progetti.passo5.incoming.effort": { one: "{count} day estimated", other: "{count} days estimated" },
  "progetti.passo5.incoming.project": "Project",
  "progetti.passo5.incoming.onBoard": "On the board:",
  "progetti.passo5.incoming.restricted": {
    one: "{count} item you cannot read",
    other: "{count} items you cannot read",
  },
} satisfies Translation<typeof it>;
