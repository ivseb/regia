import type { Translation } from "../types";
import type it from "../it/ondata2-compiti-c";

export default {
  "ondata2.c.rules.expert": "How the rules are written",
  "ondata2.c.rules.expertHint": "For whoever configures processes: the conditions with the data names.",
  "ondata2.c.rules.expertLine": "{rule}: {when}",
  "ondata2.c.eval.proposed": "· {value} proposed because {reason}",

  "ondata2.c.impacts.add": "Involve a team: add an impact",
  "ondata2.c.impacts.addHint":
    "Choose the application to change: the team that looks after it gets the impact to estimate.",
  "ondata2.c.analysis.application": "Application",
  "ondata2.c.analysis.changeKind": "Kind of change",

  "ondata2.c.estimates.title": "Missing estimates",
  "ondata2.c.estimates.waitWho": "Estimate for {application} awaited from the {team} team ({who})",
  "ondata2.c.estimates.waitTeam": "Estimate for {application} awaited from the {team} team",
  "ondata2.c.estimates.noTeam": "Estimate for {application}: the impact has no team, set it on the impact",
  "ondata2.c.estimates.where": "The team gives it from the impact, which it finds in its “To do”.",
  "ondata2.c.estimates.nudge": "Send a reminder",
  "ondata2.c.estimates.nudgeAria": "Remind {who} about the estimate for {application}",
  "ondata2.c.estimates.sent": "Reminder sent to {who}.",
  "ondata2.c.estimates.already": "Already reminded in the last 24 hours.",
  "ondata2.c.estimates.none": "The estimates have arrived: reload the page.",

  "ondata2.c.budget.estimate": "Request estimate: {range}.",
  "ondata2.c.budget.estimateUsed": "The first line starts from the highest estimate: correct it or split it if needed.",
  "ondata2.c.budget.noEstimate": "The request has no estimate yet: type the amount yourself.",
  "ondata2.c.budget.decides": "Awaiting approval: {who} decides.",
  "ondata2.c.budget.decidesHint":
    "They find it in their “To do”; once they decide, the outcome shows here and on the request.",
  "ondata2.c.budget.approverRole": "{name} ({role})",

  "ondata2.c.ranking.projects": "Project status",
  "ondata2.c.ranking.projectsHint": "The traffic lights of running projects: time, budget, risks.",

  "ondata2.c.plan.tab": "Impacts over time",
  "ondata2.c.plan.path": "demand / {key} / impacts over time",
  "ondata2.c.plan.analysisLink": "Impacts over time",

  "ondata2.c.supplier.choose": "Choose the supplier to involve them",
  "ondata2.c.supplier.chooseHint":
    "Pick the supplier in the “Supplier” row above. Then “Involve the team” proposes the work package to them: their contact accepts it, declares progress claims and delivers the deliverables.",
  "ondata2.c.supplier.chooseGo": "Choose the supplier",
  "ondata2.c.supplier.contract": "Contract",
  "ondata2.c.supplier.contractLinked": "Linked contract",
  "ondata2.c.supplier.contractNote": "From the supplier's ICT contract register.",

  "ondata2.c.notif.portalTitle": "Your notifications",
  "ondata2.c.notif.portalIntro":
    "Here is what happened to your requests: when they come back to you, when they are approved or rejected, the comments.",
  "ondata2.c.notif.portalBack": "Back to your requests",
  "ondata2.c.notif.back": "{key} is back with you: see what is needed and send it again",
  "ondata2.c.notif.approved": "{key} has been approved",
  "ondata2.c.notif.closed": "{key} is complete",
  "ondata2.c.notif.stopped": "{key} will not go ahead: {to}",
  "ondata2.c.notif.moved": "{key} moved on: it is now in “{to}”",
  "ondata2.c.notif.groupBack": "Back with you",
  "ondata2.c.notif.groupApproved": "Approved",
  "ondata2.c.notif.groupStopped": "{to}",
  "ondata2.c.notif.groupClosed": "Complete",
  "ondata2.c.notif.groupMoved": "Now in “{to}”",
  "ondata2.c.notif.kind.audit.label": "Audit",
  "ondata2.c.notif.kind.audit.hint": "Evidence requests, answers and findings from the auditor space",
  "ondata2.c.notif.estimateNudge": "{actor} is waiting for the estimate of impact {key}",

  "ondata2.c.description.help": "You can paste links and make lists with “-”.",
  "ondata2.c.comments.helpSend":
    "You can paste links, make lists with “-” and mention someone with @. ⌘/Ctrl+Enter to send.",
  "ondata2.c.notif.docNudge": "{actor} is waiting for the document “{document}” of project {project}",
} satisfies Translation<typeof it>;
