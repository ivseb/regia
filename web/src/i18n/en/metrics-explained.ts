// Traduzione inglese di it/metrics-explained.ts: le note sui testi stanno lì.
import type { Source } from "../types";

export default {
  "metrics.explained.scope_empty":
    "No {ambito} has production releases in the period: there is nothing to show for this scope yet. Pick another scope or a longer period.",
  "metrics.explained.what_counts": "What counted",
  "metrics.explained.dettaglio": "Details",
  "metrics.explained.and_others": { one: "and one more", other: "and {count} more" },
  "metrics.explained.per_service": "By service",
  "metrics.explained.per_application": "By application",
  "metrics.explained.da_dove": "Where it comes from",

  "metrics.explained.freq.count": {
    one: "{count} successful deploy to production in the period",
    other: "{count} successful deploys to production in the period",
  },
  "metrics.explained.lead.count": "{counted} of {total} deploys have a start of the change: the median is over these",
  "metrics.explained.fail.count": "{counted} failed out of {total} attempts in production",
  "metrics.explained.fail.nessuno": {
    one: "The attempt in production did not fail",
    other: "None of the {count} attempts in production failed",
  },
  "metrics.explained.fail.regola":
    'A deploy counts as failed if its status is "failed" or "rolled back", if within {ore} hours it is followed by an incident on the application, by a return to the previous version or by a hotfix (words: {parole}), or if it is linked by hand to an incident.',
  "metrics.explained.rest.count":
    "{counted} incidents resolved out of {total} opened in the period: the median runs from detection to resolution",

  "metrics.explained.fonte.release": "releases declared by the pipeline",
  "metrics.explained.fonte.pipeline": "deploys sent by the pipeline",
  "metrics.explained.fonte.gitops": "GitOps deploys",
  "metrics.explained.fonte.manual": "deploys recorded by hand",
  "metrics.explained.motivo.status": "deploy failed or rolled back",
  "metrics.explained.motivo.incident": "incident right after",
  "metrics.explained.motivo.rollback": "return to the previous version",
  "metrics.explained.motivo.hotfix": "hotfix right after",
  "metrics.explained.motivo.linked": "linked by hand to an incident",
  "metrics.explained.incidenti.regia": "Regia incidents",
  "metrics.explained.incidenti.connector": "incidents read by a connector",

  "metrics.explained.manca.no_production_env":
    "No environment is marked as production: the four metrics only look at production. Mark the environment users run on (for example prod) as production.",
  "metrics.explained.manca.no_production_deploys":
    "No deploy to production in the period. Successful releases or deploys are needed, sent by the pipeline or read by the connectors, in a production environment.",
  "metrics.explained.manca.other_environments":
    'There are deploys in other environments: see "Deploys per environment" below.',
  "metrics.explained.manca.no_start": {
    one: "{count} deploy without a start is left out of the median.",
    other: "{count} deploys without a start are left out of the median.",
  },
  "metrics.explained.manca.lead.auto":
    "A start needs one of these: commits that mention an item (for example HL-12), read by the repository connector; the check results of the same released commit (the pipeline sends check-runs and the release carries the commit); a change on the release created before the deploy.",
  "metrics.explained.manca.lead.commit":
    "The start is the first commit: commits that mention an item (for example HL-12) are needed, read by the repository connector.",
  "metrics.explained.manca.lead.check_run":
    "The start is the first check result: the pipeline must send the check-runs of the released commit, and the release must carry that commit.",
  "metrics.explained.manca.lead.change":
    "The start is when the change was created: the release must carry a change created before the deploy.",
  "metrics.explained.manca.lead.request":
    "The start is when the request was created: the release change must be linked to a request.",
  "metrics.explained.manca.no_incidents":
    'No incident in the period. Time to restore comes from incidents linked to an application or an asset ("impacts" relation), with detection and resolution, or from those read by a connector and confirmed. Fix deploys don\'t count here: they weigh on the failure rate.',
  "metrics.explained.manca.no_incidents_service":
    "Time to restore is not computed for a single service: incidents are linked to applications and assets.",
  "metrics.explained.manca.open_incidents": {
    one: "{count} incident in the period, not resolved yet: the time is computed on resolution.",
    other: "{count} incidents in the period, none resolved yet: the time is computed on resolution.",
  },

  "metrics.explained.ambienti.titolo": "Deploys per environment",
  "metrics.explained.ambienti.aiuto":
    "Successful deploys in the period, per environment. Extra information: the four metrics only look at production.",
  "metrics.explained.ambienti.nessuno": "No successful deploy in the period, in any environment.",
  "metrics.explained.ambienti.ambiente": "Environment",
  "metrics.explained.ambienti.deploy": "Deploys",
  "metrics.explained.ambienti.servizi": "Services",
  "metrics.explained.ambienti.produzione": "production",
  "metrics.explained.ambienti.per_week": "{n} a week",
} satisfies Source;
