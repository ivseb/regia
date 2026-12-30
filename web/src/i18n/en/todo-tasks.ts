// Traduzione inglese di it/todo-tasks.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/todo-tasks";

export default {
  "todo.hints.youAre": "You are: {roles}",
  "todo.hints.show": "show",
  "todo.hints.hide": "Hide",
  "todo.hints.separateLogins":
    'This is a separate section: it is not part of the "things are waiting for you" count above.',
  "todo.hints.esito.approve": "Approve: if everyone approves, the request moves to “{phase}”.",
  "todo.hints.esito.approveStay": "Approve: the request stays in its current phase.",
  "todo.hints.esito.conditions":
    "With conditions: the request moves to “{phase}” and the conditions are still to be met.",
  "todo.hints.esito.defer": "Defer: the request goes back to “{phase}” and whoever follows it receives your reason.",
  "todo.hints.esito.deferStay":
    "Defer: the request stays in its current phase and whoever follows it receives your reason.",
  "todo.hints.esito.reject": "Reject: the request moves to “{phase}” and whoever follows it receives your reason.",
  "todo.hints.esito.rejectStay":
    "Reject: the request stays in its current phase and whoever follows it receives your reason.",
  "todo.postpone.approvazione":
    "“Defer” does not decide: the request stays where it is or goes back to the stage the approval path sets, and whoever follows it receives your reason. “Reject” closes it instead: it will not be done.",
  "todo.postpone.altro":
    "“Defer” is not a no: it goes back to whoever asked, with your reason, and can be asked again. “Reject” says no to this approval.",
  "todo.postpone.deroga":
    "“Defer” is not a no: the waiver goes back to whoever asked, with your reason. “Reject” denies it: the requirement still has to be met.",
  "todo.tasks.kind.project_cancelled": "The project was cancelled: decide what to do with the request",
  "todo.tasks.cancelled.decide": "Open the request and decide",
  "todo.tasks.kind.question_answer": "You have been asked to answer",
  "todo.tasks.questions.answer": "Open and answer",
  "todo.tasks.kind.estimate_verify": "Check the estimate",
  "todo.tasks.kind.estimate_decide": "A different estimate was proposed: decide",
  "todo.tasks.estimate.verify": "Open and check",
  "todo.tasks.estimate.first": "First {who} looks at the estimate: the budget is written on it.",
  "todo.tasks.estimate.decide": "Open and decide",

  "todo.tasks.ruolo.committee.chair": "Chair of the {body}",
  "todo.tasks.ruolo.committee.secretary": "Secretary of the {body}",
  "todo.tasks.ruolo.committee.member": "Member of the {body}",
  "todo.tasks.ruolo.committee.next.chair": "Convene the meetings, decide the agenda items and approve the minutes.",
  "todo.tasks.ruolo.committee.next.secretary":
    "Prepare the agenda, convene, record the decisions and write the minutes.",
  "todo.tasks.ruolo.committee.next.member": "Attend the meetings and decide the agenda items.",
  "todo.tasks.ruolo.committee.link": "Open meetings",

  "todo.tasks.ruolo.risk.name": "Risk manager",
  "todo.tasks.ruolo.risk.next": "Assess newly reported risks and follow the treatments.",
  "todo.tasks.ruolo.risk.link": "Open the risk register",
  "todo.tasks.ruolo.compliance.name": "Compliance officer",
  "todo.tasks.ruolo.compliance.next":
    "Keep the controls in scope under watch: validate evidence and follow the auditor's requests and their deadlines.",
  "todo.tasks.ruolo.compliance.link": "Open compliance",
  "todo.tasks.ruolo.dpo.name": "DPO",
  "todo.tasks.ruolo.dpo.next":
    "Keep the record of processing and the DPIAs up to date, and notify data breaches within 72 hours.",
  "todo.tasks.ruolo.dpo.link": "Open privacy",
  "todo.tasks.ruolo.auditor.name": "Auditor",
  "todo.tasks.ruolo.auditor.next":
    "Open an engagement, draw samples, request evidence from the owners and record the findings.",
  "todo.tasks.ruolo.auditor.link": "Open the auditor workspace",
  "todo.tasks.ruolo.architect.name": "Architect",
  "todo.tasks.ruolo.architect.next":
    "Keep applications and assets up to date and look at how requests impact the applications.",
  "todo.tasks.ruolo.architect.link": "Open architecture",
  "todo.tasks.ruolo.tester.name": "Tester",
  "todo.tasks.ruolo.tester.next": "Run the test cases assigned to you.",
  "todo.tasks.ruolo.tester.link": "Open tests",
  "todo.tasks.ruolo.continuity.name": "Business continuity",
  "todo.tasks.ruolo.continuity.next": "Keep BIAs and continuity plans up to date and organize the exercises.",
  "todo.tasks.ruolo.continuity.link": "Open continuity",
  "todo.tasks.ruolo.security.name": "Security operations",
  "todo.tasks.ruolo.security.next":
    "Follow the vulnerabilities assigned to you and the teams' overdue ones, approve the actions allowed in CI and report the risks you see.",
  "todo.tasks.ruolo.security.link": "Open vulnerabilities",
  "todo.tasks.ruolo.incident.name": "Incident manager",
  "todo.tasks.ruolo.incident.next": "Classify incidents and meet the deadlines for notifying the authorities.",
  "todo.tasks.ruolo.incident.link": "Open incidents",
  "todo.tasks.ruolo.knowledge.name": "Document reviewer",
  "todo.tasks.ruolo.knowledge.next": "Review and approve the documents assigned to you.",
  "todo.tasks.ruolo.knowledge.link": "Open documents",

  "todo.tasks.sec.meetings": "Meetings",
  "todo.tasks.hint.meetings":
    "Meetings of the committees you chair or are secretary of: agenda to prepare, meeting to convene or record, minutes to write or approve.",
  "todo.tasks.sec.risks": "Risks to assess or treat",
  "todo.tasks.hint.risks":
    "Newly reported risks to assess, and risks you own whose treatment is to choose, overdue or due for review.",
  "todo.tasks.sec.auditWatch": "Open auditor requests",
  "todo.tasks.hint.auditWatch":
    "Read only: the auditor's open requests on the controls in scope, addressed to their owners, with the deadlines.",

  "todo.tasks.kind.update_asked": "You were asked for an updated status report",
  "todo.tasks.update.write": "Write the status report",
  "todo.tasks.kind.project_setup": "Approved: the project needs setting up",
  "todo.tasks.kind.project_follow": "Approved: moves on with the project",
  "todo.tasks.kind.risk_assess": "Risk to assess",
  "todo.tasks.kind.risk_treat": "Treatment to choose",
  "todo.tasks.kind.risk_treatment_late": "Treatment overdue",
  "todo.tasks.kind.risk_review": "Risk due for review",
  "todo.tasks.kind.meeting_agenda": "Agenda to prepare",
  "todo.tasks.kind.meeting_convene": "Meeting to convene",
  "todo.tasks.kind.meeting_record": "Meeting to record",
  "todo.tasks.kind.meeting_minutes": "Minutes to write",
  "todo.tasks.kind.meeting_approve": "Minutes to approve",
  "todo.tasks.kind.audit_watch": "Auditor request",

  "todo.tasks.setup.context": "Project {key} · {title}",
  "todo.tasks.setup.go": "Set up project {key}",
  "todo.tasks.setup.openRequest": "Open the request",
  "todo.tasks.follow.go": "Move on with project {key}",

  "todo.tasks.risk.reportedBy": "Reported by {name}",
  "todo.tasks.risk.assess": "Assess the risk",
  "todo.tasks.risk.treat": "Choose the treatment",
  "todo.tasks.risk.treatmentLate": "Update the treatment",
  "todo.tasks.risk.review": "Review the risk",

  "todo.tasks.meeting.when": "Meeting on {date}",
  "todo.tasks.meeting.agenda": "Prepare the agenda",
  "todo.tasks.meeting.convene": "Convene the meeting",
  "todo.tasks.meeting.record": "Record the meeting",
  "todo.tasks.meeting.minutes": "Write the minutes",
  "todo.tasks.meeting.approve": "Approve the minutes",

  "todo.tasks.audit.to": "Addressed to {name}",
  "todo.tasks.audit.open": "Open the control",

  "todo.tasks.done.epic": "Epic {key} was created on the {board} board.",
  "todo.tasks.done.addStories": "Add stories",
  "todo.tasks.done.open": "Open {key}",

  "todo.tasks.decision.budget": "Approval of the {year} budget (v{version})",
  "todo.tasks.decision.budgetPlain": "Budget approval",
  "todo.tasks.decision.transfer": "Approval of a budget transfer",
  "todo.tasks.decision.change": "Approval of a change request",
  "todo.tasks.decision.request": "Approval of the request",
  "todo.mustKnow": "Good to know",
  "todo.mustKnow.critiche": { one: "one critical vulnerability", other: "{count} critical vulnerabilities" },
  "todo.jumpTo.decisions": "Decisions",
  "todo.jumpTo.reviews": "Reviews",
  "todo.jumpTo.verify": "Checks",
  "todo.jumpTo.impacts": "Impacts",
  "todo.jumpTo.time": "Timesheets and reports",
  "todo.jumpTo.reports": "Reports",
  "todo.jumpTo.mentions": "Mentions",
  "todo.jumpTo.config": "Changes",
  "todo.jumpTo.requests": "Requests",
  "todo.jumpTo.projects": "Projects",
  "todo.jumpTo.tests": "Tests",
  "todo.jumpTo.security": "Security",
  "todo.jumpTo.deadlines": "Deadlines",
  "todo.jumpTo.audit": "Auditor",
  "todo.jumpTo.checks": "To review",
  "todo.jumpTo.readings": "Readings",
  "todo.jumpTo.risks": "Risks",
  "todo.jumpTo.meetings": "Meetings",
  "todo.jumpTo.audit_watch": "Auditor in progress",
  "todo.jumpTo.waiting": "Waiting for others",
  "todo.jumpTo.setup": "Configuration",
  "todo.jumpTo.conditions": "Conditions",
  "todo.jumpTo.agenda": "Agenda",
  "todo.jumpTo.access": "Access",
} satisfies Translation<typeof it>;
