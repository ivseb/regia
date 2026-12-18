import type { Translation } from "../types";
import type it from "../it/percorso";

export default {
  "percorso.mappa": "See the process map",
  "percorso.fai.team_senza_membri": "Add people to the team",
  "percorso.fai.team_senza_spazio": "Give the team a delivery space",
  "percorso.fai.processo_non_pubblicato": "Publish the process",
  "percorso.fai.processo_di_partenza": "Adapt the processes",
  "percorso.fai.valutazione_team_senza_membri": "Add people to the reviewing team",
  "percorso.fai.valutazione_senza_regola": "Have a process open the review",
  "percorso.fai.regola_valutazione_mancante": "Fix the rule in the process",
  "percorso.fai.approvazione_senza_politica": "Choose who approves",
  "percorso.fai.spazio_senza_responsabile": "Give the space an owner",
  "percorso.fai.spazio_team_senza_referente": "Choose the team's contact",
  "percorso.fai.ruoli_scoperti": "Give a role to someone who can do them",
  "percorso.inizia": "Start here",
  "percorso.issue.team_senza_membri": { one: "{count} team with no members", other: "{count} teams with no members" },
  "percorso.issue.ruoli_scoperti": {
    one: "{count} action nobody but you can do",
    other: "{count} actions nobody but you can do",
  },
  "percorso.issue.team_senza_spazio": {
    one: "{count} team with no delivery space",
    other: "{count} teams with no delivery space",
  },
  "percorso.issue.processo_non_pubblicato": {
    one: "{count} process with no published version",
    other: "{count} processes with no published version",
  },
  "percorso.issue.processo_di_partenza": "You only have the starter processes: adapt them to your organization",
  "percorso.issue.valutazione_team_senza_membri": {
    one: "{count} review team with no members",
    other: "{count} review teams with no members",
  },
  "percorso.issue.valutazione_senza_regola": {
    one: "{count} review type that no process opens",
    other: "{count} review types that no process opens",
  },
  "percorso.issue.regola_valutazione_mancante": {
    one: "{count} rule opens an archived or missing review",
    other: "{count} rules open an archived or missing review",
  },
  "percorso.issue.approvazione_senza_politica": {
    one: "{count} approval with no active policy",
    other: "{count} approvals with no active policy",
  },
  "percorso.issue.spazio_senza_responsabile": {
    one: "{count} documentation space with no owner",
    other: "{count} documentation spaces with no owner",
  },
  "percorso.issue.spazio_team_senza_referente": {
    one: "{count} team space with no team lead: pick the team lead",
    other: "{count} team spaces with no team lead: pick each team's lead",
  },
} satisfies Translation<typeof it>;
