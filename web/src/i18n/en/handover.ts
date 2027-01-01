// Traduzione inglese di it/handover.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/handover";

export default {
  "handover.page.niente":
    "Nothing is left pending: no roles, assignments, approvals, teams, spaces or delegations, and no open activity, condition, vulnerability, test or audit request.",
  "handover.page.titolo": {
    one: "Suspending {who} leaves {count} thing without an owner:",
    other: "Suspending {who} leaves {count} things without an owner:",
  },
  "handover.page.kind.role": "Roles on open elements",
  "handover.page.kind.control": "Controls they own",
  "handover.page.kind.approval": "Approvals awaiting their decision",
  "handover.page.kind.body": "Chair, secretary or member of boards and committees",
  "handover.page.kind.team": "Teams they lead",
  "handover.page.kind.space": "Spaces they own",
  "handover.page.kind.unit": "Organizational units they manage",
  "handover.page.kind.assignment": "Assignments on units",
  "handover.page.kind.config": "Configuration delegations",
  "handover.page.kind.delegation": "Substitutions where they are the substitute",
  "handover.page.kind.work": "Activities and other open work assigned",
  "handover.page.kind.condition": "Approval conditions to meet",
  "handover.page.kind.finding": "Vulnerabilities taken on",
  "handover.page.kind.test": "Tests to run",
  "handover.page.kind.audit_request": "Audit requests to answer",
  "handover.page.withDetail": "{title} ({detail})",
  "handover.page.more": { one: "and one more item", other: "and {count} more items" },
  "handover.page.ruolo": "{role} of “{title}” ({type})",
  "handover.page.passo": "“{title}”, step {step}",
  "handover.page.incarico": "{role} on “{unit}”",
  "handover.page.delegateArea": "{area}: the whole area",
  "handover.page.delegateSubject": "{area}: {key}",
  "handover.page.sostituto": "substitutes {who} until {until}",
  "handover.page.substitutesNote":
    "Substitutions where they are the substitute are closed: whoever named them picks someone else.",
  "handover.page.switchTo": "Hand everything over to",
  "handover.page.switchAndSuspend": "Hand over and suspend",
  "handover.page.suspendWithout": "Suspend without handing over",
  "handover.page.motivo": "Handover for the suspension of {who}",
  "handover.page.parziale":
    "{moved} items handed over, {failed} not: the suspension waits. Fix the rows with an error or suspend without handing them over.",
} satisfies Translation<typeof it>;
