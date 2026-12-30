// Traduzione inglese di it/roles-guide.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/roles-guide";

export default {
  "roles.guide.persone": "Roles for people",
  "roles.guide.machines": "Roles for machines (API tokens)",
  "roles.guide.machinesHelp":
    "They are for the API tokens of pipelines and evidence collection: a person has no use for them.",
  "roles.guide.pm":
    'The project manager is not a role here: you choose it in each project (the project page, "People"). To work on a project the person needs the "Editor" role, which lets them create and edit items.',
  "roles.guide.secretary":
    "Chair, secretary and members of a committee are not roles: you choose them in the committee (Governance → Bodies and meetings).",
  "roles.guide.desc.tenant_admin":
    "Manages people, roles, groups, security and integrations; sees and does everything.",
  "roles.guide.desc.editor":
    "Creates and edits requests, work items and documents, and comments: the basic role of anyone who works here.",
  "roles.guide.desc.viewer": "Reads the organization's items without changing them.",
  "roles.guide.desc.auditor": "Reads the items and the audit log, for checks.",
  "roles.guide.desc.finance": "Prepares and reviews budgets, records costs and sees rates.",
  "roles.guide.desc.requester": "Opens requests from the portal and follows their own.",
  "roles.guide.desc.process_admin": "Configures processes, phases, gates and rules, and reviews with questionnaires.",
  "roles.guide.desc.architect": "Manages the catalogue of applications, logical assets and teams, and works on items.",
  "roles.guide.desc.portfolio_manager": "Configures scorecards, ranking and governance bodies; reads the area budgets.",
  "roles.guide.desc.campaign_manager":
    "Creates, opens and closes the campaigns that collect a year's requests, with their rules.",
  "roles.guide.desc.assessor":
    "Reads, asks for clarifications and records opinions. Which opinions a person gives depends on their department.",
  "roles.guide.desc.fields_admin": "Creates and edits custom fields.",
  "roles.guide.desc.release_gate": "For pipeline API tokens: reads the outcome of the release gate.",
  "roles.guide.desc.pipeline":
    "For pipeline API tokens: sends results, releases, deployments, SBOMs and vulnerabilities and asks for the gate.",
  "roles.guide.desc.evidence_collector": "For collector API tokens: records control evidence automatically.",
  "roles.guide.desc.access_manager": "Launches and closes access review campaigns and applies revocations.",
  "roles.guide.desc.compliance_officer": "Manages regulatory catalogues, controls and compliance evidence.",
  "roles.guide.desc.devsecops_admin":
    "Decides the release gate rules and the vulnerability fix times, and approves exceptions.",
  "roles.guide.desc.security_ops": "Takes charge of vulnerabilities and reports risks and incidents.",
  "roles.guide.desc.continuity_manager": "Starts and approves BIAs, plans resilience tests and configures continuity.",
  "roles.guide.desc.requirements_admin": "Manages requirement catalogues, baselines and waiver rules.",
  "roles.guide.desc.risk_manager": "Assesses and treats risks, manages ICT providers and contracts.",
  "roles.guide.desc.incident_manager":
    "Classifies incidents and keeps their timeline, regulatory notifications and postmortem.",
  "roles.guide.desc.dpo": "Keeps the record of processing and the DPIAs, and records notifications to the authority.",
  "roles.guide.desc.test_manager":
    "Writes test cases, organizes the plan in folders, plans cycles and configures testing.",
  "roles.guide.desc.tester": "Runs the tests of the cycles step by step and opens bugs from failed steps.",
  "roles.guide.desc.release_manager": "Plans releases, links items and generates the change certification.",
  "roles.guide.desc.external_reviewer":
    "Someone outside the organization: reads everything read-only, with an expiry date, and never signs.",
  "roles.guide.desc.unit_read": "On a unit: reads the work of the unit and its sub-units.",
  "roles.guide.desc.unit_business":
    "On a unit: reads and comments on the work; on programmes it follows the business side.",
  "roles.guide.desc.unit_test": "On a unit: reads and comments on the work; on programmes it runs acceptance testing.",
  "roles.guide.desc.unit_delivery":
    "On a unit: reads, edits, orders and comments on the work; on programmes it develops it.",
  "roles.guide.desc.unit_coordinate": "On a unit: reads the work and orders the teams' backlog.",
  "roles.guide.desc.unit_rank": "On a unit: reads the work and orders the backlog, without editing it.",
  "roles.guide.desc.unit_manager":
    "Whoever leads the unit: reads, edits and comments on the work of the unit and its sub-units.",
  "roles.guide.desc.contributor": "Whoever belongs to the unit: reads, edits and comments on the unit's work.",
  "roles.guide.desc.company_member":
    "Whoever belongs to the company: reads and comments on company items and opens requests. Edits only what they opened, until it is taken on, and what is assigned to them.",
  "roles.guide.desc.config_processes": "Configures processes: phases, gates and rules.",
  "roles.guide.desc.config_reviews": "Configures assessment templates and types.",
  "roles.guide.desc.config_requirements": "Configures the requirement catalogues.",
  "roles.guide.desc.config_devsecops": "Configures the DevSecOps rules and the release gate.",
  "roles.guide.desc.config_approvals": "Configures the approval flows.",
  "roles.guide.desc.config_portal": "Configures the items of the request portal.",
  "roles.guide.desc.config_governance": "Configures the governance bodies.",
  "roles.guide.desc.config_organization": "Configures the company calendar: working days and holidays.",
  "roles.guide.desc.config_compliance": "Configures compliance catalogues and controls.",
  "roles.guide.desc.config_risks": "Configures the risk register.",
  "roles.guide.desc.config_continuity": "Configures business continuity.",
  "roles.guide.desc.config_documents": "Configures the document page templates of every space.",
  "roles.peopleChange.changeTitle": "Why are you changing {role}?",
  "roles.peopleChange.removeTitle": "Why are you removing {name} from the {role} role?",
  "roles.peopleChange.reasonHelp": "The reason stays in the item's history.",
} satisfies Translation<typeof it>;
