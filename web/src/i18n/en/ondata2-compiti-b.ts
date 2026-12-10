// Second task-based review, wave B: every screen must make the next step obvious. Roles with a
// one-line description and machine roles apart, delegates in the third person, "Whole area" of
// Who approves explained, processes without delegation, testing roles, the test plan as folders,
// dependencies between applications kept apart from the rest, continuity on the application page,
// owner of the BIA, controlled document at the top of the page and "New document", "+ Create" with
// "Report a risk", application and test case.
import type { Translation } from "../types";
import type it from "../it/ondata2-compiti-b";

export default {
  "ondata2.b.ruoli.persone": "Roles for people",
  "ondata2.b.ruoli.macchine": "Roles for machines (API tokens)",
  "ondata2.b.ruoli.macchineAiuto": "They are for the API tokens of pipelines and evidence collection: a person has no use for them.",
  "ondata2.b.ruoli.pm": "The project manager is not a role here: you choose it in each project (the project page, \"People\"). To work on a project the person needs the \"Editor\" role, which lets them create and edit items.",
  "ondata2.b.ruoli.segretario": "Chair, secretary and members of a committee are not roles: you choose them in the committee (Governance → Bodies and meetings).",
  "ondata2.b.ruoli.desc.tenant_admin": "Manages people, roles, groups, security and integrations; sees and does everything.",
  "ondata2.b.ruoli.desc.editor": "Creates and edits requests, work items and documents, and comments: the basic role of anyone who works here.",
  "ondata2.b.ruoli.desc.viewer": "Reads the organization's items without changing them.",
  "ondata2.b.ruoli.desc.auditor": "Reads the items and the audit log, for checks.",
  "ondata2.b.ruoli.desc.finance": "Prepares and reviews budgets, records costs and sees rates.",
  "ondata2.b.ruoli.desc.requester": "Opens requests from the portal and follows their own.",
  "ondata2.b.ruoli.desc.process_admin": "Configures processes, phases, gates and rules, and reviews with questionnaires.",
  "ondata2.b.ruoli.desc.architect": "Manages the catalogue of applications, logical assets and teams, and works on items.",
  "ondata2.b.ruoli.desc.portfolio_manager": "Configures scorecards, ranking and governance bodies.",
  "ondata2.b.ruoli.desc.assessor": "Member of a review team: reads, asks for clarifications and decides the reviews of their team.",
  "ondata2.b.ruoli.desc.fields_admin": "Creates and edits custom fields.",
  "ondata2.b.ruoli.desc.release_gate": "For pipeline API tokens: reads the outcome of the release gate.",
  "ondata2.b.ruoli.desc.pipeline": "For pipeline API tokens: sends results, releases, deployments, SBOMs and vulnerabilities and asks for the gate.",
  "ondata2.b.ruoli.desc.evidence_collector": "For collector API tokens: records control evidence automatically.",
  "ondata2.b.ruoli.desc.access_manager": "Launches and closes access review campaigns and applies revocations.",
  "ondata2.b.ruoli.desc.compliance_officer": "Manages regulatory catalogues, controls and compliance evidence.",
  "ondata2.b.ruoli.desc.devsecops_admin": "Decides the release gate rules and the vulnerability fix times, and approves exceptions.",
  "ondata2.b.ruoli.desc.security_ops": "Takes charge of vulnerabilities and reports risks and incidents.",
  "ondata2.b.ruoli.desc.continuity_manager": "Starts and approves BIAs, plans resilience tests and configures continuity.",
  "ondata2.b.ruoli.desc.requirements_admin": "Manages requirement catalogues, baselines and waiver rules.",
  "ondata2.b.ruoli.desc.risk_manager": "Assesses and treats risks, manages ICT providers and contracts.",
  "ondata2.b.ruoli.desc.incident_manager": "Classifies incidents and keeps their timeline, regulatory notifications and postmortem.",
  "ondata2.b.ruoli.desc.dpo": "Keeps the record of processing and the DPIAs, and records notifications to the authority.",
  "ondata2.b.ruoli.desc.test_manager": "Writes test cases, organizes the plan in folders, plans cycles and configures testing.",
  "ondata2.b.ruoli.desc.tester": "Runs the tests of the cycles step by step and opens bugs from failed steps.",
  "ondata2.b.ruoli.desc.release_manager": "Plans releases, links items and generates the change certification.",

  "ondata2.b.sostituti.ambitoAltro": "Decides in place of {name} the approval steps waiting for {name}: requests, budgets, timesheets and the others. They do not chair meetings or vote in place of {name} on boards: for those, change the role in “Boards and meetings”.",

  "ondata2.b.resp.tutta.approvals": "\"Whole area\" gives power over every approval flow, including future ones: requests, projects, budgets, waivers, gates and the others.",
  "ondata2.b.resp.tutta.generico": "\"Whole area\" gives power over every object of the area, including future ones.",
  "ondata2.b.resp.tutta.oggi": "Today it covers: {list}.",
  "ondata2.b.resp.tutta.suggerimento": "If one object is enough, choose \"A single object\".",

  "ondata2.b.processi.senzaDelega.titolo": "You need the Processes delegation",
  "ondata2.b.processi.senzaDelega.testo": "Processes are seen and edited by whoever has the delegation for the Processes area, or for a single process. Ask {nomi}: it is assigned in Configuration → People → Owners.",
  "ondata2.b.chi.amministratore": "whoever administers the organization",

  "ondata2.b.test.piano.cartelle": "There is no \"New plan\": the plan is the folders. Create a folder for each plan (for example one per release or per application) and put the cases in it.",
  "ondata2.b.test.piano.soloLettura": "Here you can only browse: creating cases and folders takes the \"Test manager\" role; running tests, in Cycles, the \"Tester\" role.",
  "ondata2.b.test.piano.soloScrittura": "Creating cases and folders takes the \"Test manager\" role. Tests are run in Cycles.",
  "ondata2.b.test.cicli.soloLettura": "Here you can only browse: running tests takes the \"Tester\" role, creating a cycle the \"Test manager\" role.",
  "ondata2.b.test.cicli.soloNuovo": "Creating a cycle takes the \"Test manager\" role.",
  "ondata2.b.test.concede": "Roles are granted by {nomi}.",

  "ondata2.b.dip.architettura": "Between applications and assets",
  "ondata2.b.dip.lavoro": "Between work items",
  "ondata2.b.dip.lavoroAiuto": "Work packages, impacts and other items that depend on each other: they are not applications, even when the title repeats an application's name.",
  "ondata2.b.dip.di": "{type} of {parent}",

  "ondata2.b.cont.capability": "Capabilities served and their BIA",
  "ondata2.b.cont.nessunaCapability": "The application does not support any capability yet: without one, no BIA asks it for an RTO and RPO.",
  "ondata2.b.cont.collega": "Link the capabilities",
  "ondata2.b.cont.senzaBia": "No BIA",
  "ondata2.b.cont.apri": "Open",
  "ondata2.b.cont.avvia": "Start the BIA",
  "ondata2.b.cont.avviaAria": "Start the BIA of {name}",
  "ondata2.b.cont.chiAvvia": "The BIA is started by whoever has the \"Business continuity manager\" role.",

  "ondata2.b.bia.titolare": "Owner",
  "ondata2.b.bia.nessunTitolare": "nobody",

  "ondata2.b.doc.bozza.titolo": "Draft · not controlled",
  "ondata2.b.doc.bozza.testo": "Anyone who can write edits it at any time and it has no approved version. If it is a procedure or a policy, make it controlled: it goes through review and approval and readers always see the version in force.",
  "ondata2.b.doc.bozza.azione": "Make it controlled",
  "ondata2.b.doc.control.servono": "Choose at least one reviewer and one approver: without them, \"Send for review\" stays blocked.",
  "ondata2.b.doc.nuovo": "New document",
  "ondata2.b.doc.spazio": "Space",

  "ondata2.b.crea.kind.risk_report": "Report a risk",
  "ondata2.b.crea.kind.application": "Application",
  "ondata2.b.crea.kind.test_case": "Test case",
  "ondata2.b.crea.segnala.testo": "A report asks for description, category, assessment and what is exposed: you fill it in the Risks form.",
  "ondata2.b.crea.segnala.apri": "Open the report form",
  "ondata2.b.crea.spazioTest": "Test space",
} satisfies Translation<typeof it>;
