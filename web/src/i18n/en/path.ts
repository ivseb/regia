// Traduzione inglese di it/path.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/path";

export default {
  "path.mappa": "See the process map",
  "path.fai.team_without_members": "Add people to the team",
  "path.fai.team_without_space": "Give the team a delivery space",
  "path.fai.process_not_published": "Publish the process",
  "path.fai.starter_process": "Adapt the processes",
  "path.fai.assessment_team_without_members": "Add people to the reviewing team",
  "path.fai.assessment_without_rule": "Have a process open the review",
  "path.fai.missing_assessment_rule": "Fix the rule in the process",
  "path.fai.approval_without_policy": "Choose who approves",
  "path.fai.space_without_owner": "Give the space an owner",
  "path.fai.team_space_without_contact": "Choose the team's contact",
  "path.fai.uncovered_roles": "Give a role to someone who can do them",
  "path.inizia": "Start here",
  "path.issue.team_without_members": { one: "{count} team with no members", other: "{count} teams with no members" },
  "path.issue.uncovered_roles": {
    one: "{count} action nobody but you can do",
    other: "{count} actions nobody but you can do",
  },
  "path.issue.team_without_space": {
    one: "{count} team with no delivery space",
    other: "{count} teams with no delivery space",
  },
  "path.issue.process_not_published": {
    one: "{count} process with no published version",
    other: "{count} processes with no published version",
  },
  "path.issue.starter_process": "You only have the starter processes: adapt them to your organization",
  "path.issue.assessment_team_without_members": {
    one: "{count} review team with no members",
    other: "{count} review teams with no members",
  },
  "path.issue.assessment_without_rule": {
    one: "{count} review type that no process opens",
    other: "{count} review types that no process opens",
  },
  "path.issue.missing_assessment_rule": {
    one: "{count} rule opens an archived or missing review",
    other: "{count} rules open an archived or missing review",
  },
  "path.issue.approval_without_policy": {
    one: "{count} approval with no active policy",
    other: "{count} approvals with no active policy",
  },
  "path.issue.space_without_owner": {
    one: "{count} documentation space with no owner",
    other: "{count} documentation spaces with no owner",
  },
  "path.issue.team_space_without_contact": {
    one: "{count} team space with no team lead: pick the team lead",
    other: "{count} team spaces with no team lead: pick each team's lead",
  },
} satisfies Translation<typeof it>;
