// Traduzione inglese di it/path.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/path";

export default {
  "path.mappa": "See the process map",
  "path.fai.team_senza_membri": "Add people to the team",
  "path.fai.team_senza_spazio": "Give the team a delivery space",
  "path.fai.processo_non_pubblicato": "Publish the process",
  "path.fai.processo_di_partenza": "Adapt the processes",
  "path.fai.valutazione_team_senza_membri": "Add people to the reviewing team",
  "path.fai.valutazione_senza_regola": "Have a process open the review",
  "path.fai.regola_valutazione_mancante": "Fix the rule in the process",
  "path.fai.approvazione_senza_politica": "Choose who approves",
  "path.fai.spazio_senza_responsabile": "Give the space an owner",
  "path.fai.spazio_team_senza_referente": "Choose the team's contact",
  "path.fai.ruoli_scoperti": "Give a role to someone who can do them",
  "path.inizia": "Start here",
  "path.issue.team_senza_membri": { one: "{count} team with no members", other: "{count} teams with no members" },
  "path.issue.ruoli_scoperti": {
    one: "{count} action nobody but you can do",
    other: "{count} actions nobody but you can do",
  },
  "path.issue.team_senza_spazio": {
    one: "{count} team with no delivery space",
    other: "{count} teams with no delivery space",
  },
  "path.issue.processo_non_pubblicato": {
    one: "{count} process with no published version",
    other: "{count} processes with no published version",
  },
  "path.issue.processo_di_partenza": "You only have the starter processes: adapt them to your organization",
  "path.issue.valutazione_team_senza_membri": {
    one: "{count} review team with no members",
    other: "{count} review teams with no members",
  },
  "path.issue.valutazione_senza_regola": {
    one: "{count} review type that no process opens",
    other: "{count} review types that no process opens",
  },
  "path.issue.regola_valutazione_mancante": {
    one: "{count} rule opens an archived or missing review",
    other: "{count} rules open an archived or missing review",
  },
  "path.issue.approvazione_senza_politica": {
    one: "{count} approval with no active policy",
    other: "{count} approvals with no active policy",
  },
  "path.issue.spazio_senza_responsabile": {
    one: "{count} documentation space with no owner",
    other: "{count} documentation spaces with no owner",
  },
  "path.issue.spazio_team_senza_referente": {
    one: "{count} team space with no team lead: pick the team lead",
    other: "{count} team spaces with no team lead: pick each team's lead",
  },
} satisfies Translation<typeof it>;
