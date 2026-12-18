import type { Translation } from "../types";
import type it from "../it/ondata-compiti-a";

export default {
  "ondata.compiti.nav.committees": "Boards and meetings",

  "ondata.compiti.ruolo.committee.chair": "Chair of the {body}",
  "ondata.compiti.ruolo.committee.secretary": "Secretary of the {body}",
  "ondata.compiti.ruolo.committee.member": "Member of the {body}",
  "ondata.compiti.ruolo.committee.next.chair": "Convene the meetings, decide the agenda items and approve the minutes.",
  "ondata.compiti.ruolo.committee.next.secretary":
    "Prepare the agenda, convene, record the decisions and write the minutes.",
  "ondata.compiti.ruolo.committee.next.member": "Attend the meetings and decide the agenda items.",
  "ondata.compiti.ruolo.committee.link": "Open meetings",

  "ondata.compiti.ruolo.risk.name": "Risk manager",
  "ondata.compiti.ruolo.risk.next": "Assess newly reported risks and follow the treatments.",
  "ondata.compiti.ruolo.risk.link": "Open the risk register",
  "ondata.compiti.ruolo.compliance.name": "Compliance officer",
  "ondata.compiti.ruolo.compliance.next":
    "Keep the controls in scope under watch: validate evidence and follow the auditor's requests and their deadlines.",
  "ondata.compiti.ruolo.compliance.link": "Open compliance",
  "ondata.compiti.ruolo.dpo.name": "DPO",
  "ondata.compiti.ruolo.dpo.next":
    "Keep the record of processing and the DPIAs up to date, and notify data breaches within 72 hours.",
  "ondata.compiti.ruolo.dpo.link": "Open privacy",
  "ondata.compiti.ruolo.auditor.name": "Auditor",
  "ondata.compiti.ruolo.auditor.next":
    "Open an engagement, draw samples, request evidence from the owners and record the findings.",
  "ondata.compiti.ruolo.auditor.link": "Open the auditor workspace",
  "ondata.compiti.ruolo.architect.name": "Architect",
  "ondata.compiti.ruolo.architect.next":
    "Keep applications and assets up to date and look at how requests impact the applications.",
  "ondata.compiti.ruolo.architect.link": "Open architecture",
  "ondata.compiti.ruolo.tester.name": "Tester",
  "ondata.compiti.ruolo.tester.next": "Run the test cases assigned to you.",
  "ondata.compiti.ruolo.tester.link": "Open tests",
  "ondata.compiti.ruolo.continuity.name": "Business continuity",
  "ondata.compiti.ruolo.continuity.next": "Keep BIAs and continuity plans up to date and organize the exercises.",
  "ondata.compiti.ruolo.continuity.link": "Open continuity",
  "ondata.compiti.ruolo.security.name": "Security operations",
  "ondata.compiti.ruolo.security.next":
    "Follow the vulnerabilities assigned to you and the teams' overdue ones, approve the actions allowed in CI and report the risks you see.",
  "ondata.compiti.ruolo.security.link": "Open vulnerabilities",
  "ondata.compiti.ruolo.incident.name": "Incident manager",
  "ondata.compiti.ruolo.incident.next": "Classify incidents and meet the deadlines for notifying the authorities.",
  "ondata.compiti.ruolo.incident.link": "Open incidents",
  "ondata.compiti.ruolo.knowledge.name": "Document reviewer",
  "ondata.compiti.ruolo.knowledge.next": "Review and approve the documents assigned to you.",
  "ondata.compiti.ruolo.knowledge.link": "Open documents",

  "ondata.compiti.sec.meetings": "Meetings",
  "ondata.compiti.hint.meetings":
    "Meetings of the committees you chair or are secretary of: agenda to prepare, meeting to convene or record, minutes to write or approve.",
  "ondata.compiti.sec.risks": "Risks to assess or treat",
  "ondata.compiti.hint.risks":
    "Newly reported risks to assess, and risks you own whose treatment is to choose, overdue or due for review.",
  "ondata.compiti.sec.auditWatch": "Open auditor requests",
  "ondata.compiti.hint.auditWatch":
    "Read only: the auditor's open requests on the controls in scope, addressed to their owners, with the deadlines.",

  "ondata.compiti.kind.update_asked": "You were asked for an updated status report",
  "ondata.compiti.update.write": "Write the status report",
  "ondata.compiti.kind.project_setup": "Approved: the project needs setting up",
  "ondata.compiti.kind.project_follow": "Approved: moves on with the project",
  "ondata.compiti.kind.risk_assess": "Risk to assess",
  "ondata.compiti.kind.risk_treat": "Treatment to choose",
  "ondata.compiti.kind.risk_treatment_late": "Treatment overdue",
  "ondata.compiti.kind.risk_review": "Risk due for review",
  "ondata.compiti.kind.meeting_agenda": "Agenda to prepare",
  "ondata.compiti.kind.meeting_convene": "Meeting to convene",
  "ondata.compiti.kind.meeting_record": "Meeting to record",
  "ondata.compiti.kind.meeting_minutes": "Minutes to write",
  "ondata.compiti.kind.meeting_approve": "Minutes to approve",
  "ondata.compiti.kind.audit_watch": "Auditor request",

  "ondata.compiti.setup.context": "Project {key} · {title}",
  "ondata.compiti.setup.go": "Set up project {key}",
  "ondata.compiti.setup.openRequest": "Open the request",
  "ondata.compiti.follow.go": "Move on with project {key}",

  "ondata.compiti.risk.reportedBy": "Reported by {name}",
  "ondata.compiti.risk.assess": "Assess the risk",
  "ondata.compiti.risk.treat": "Choose the treatment",
  "ondata.compiti.risk.treatmentLate": "Update the treatment",
  "ondata.compiti.risk.review": "Review the risk",

  "ondata.compiti.meeting.when": "Meeting on {date}",
  "ondata.compiti.meeting.agenda": "Prepare the agenda",
  "ondata.compiti.meeting.convene": "Convene the meeting",
  "ondata.compiti.meeting.record": "Record the meeting",
  "ondata.compiti.meeting.minutes": "Write the minutes",
  "ondata.compiti.meeting.approve": "Approve the minutes",

  "ondata.compiti.audit.to": "Addressed to {name}",
  "ondata.compiti.audit.open": "Open the control",

  "ondata.compiti.done.epic": "Epic {key} was created on the {board} board.",
  "ondata.compiti.done.addStories": "Add stories",
  "ondata.compiti.done.open": "Open {key}",

  "ondata.compiti.decision.budget": "Approval of the {year} budget (v{version})",
  "ondata.compiti.decision.budgetPlain": "Budget approval",
  "ondata.compiti.decision.transfer": "Approval of a budget transfer",
  "ondata.compiti.decision.change": "Approval of a change request",
  "ondata.compiti.decision.request": "Approval of the request",

  "ondata.compiti.backlog.emptyEpics": "Epics without stories",
  "ondata.compiti.backlog.emptyEpicsHint":
    "Epics are not planned in sprints: open the epic and add the stories, then plan them here.",
  "ondata.compiti.backlog.addStoriesTo": "Add stories to {key}",
} satisfies Translation<typeof it>;
