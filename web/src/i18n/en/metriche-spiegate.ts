// Delivery metrics (/devsecops/metriche, web/src/pages/Dora.tsx): what each metric counted in the
// period, what is missing when it is empty, and deploys per environment.
import type { Source } from "../types";

export default {
  "metriche_spiegate.cosa_conta": "What counted",
  "metriche_spiegate.dettaglio": "Details",
  "metriche_spiegate.e_altri": { one: "and one more", other: "and {count} more" },
  "metriche_spiegate.per_servizio": "By service",
  "metriche_spiegate.per_applicazione": "By application",
  "metriche_spiegate.da_dove": "Where it comes from",

  "metriche_spiegate.freq.conteggio": { one: "{count} successful deploy to production in the period", other: "{count} successful deploys to production in the period" },
  "metriche_spiegate.lead.conteggio": "{counted} of {total} deploys have a start of the change: the median is over these",
  "metriche_spiegate.fail.conteggio": "{counted} failed out of {total} attempts in production",
  "metriche_spiegate.fail.nessuno": { one: "The attempt in production did not fail", other: "None of the {count} attempts in production failed" },
  "metriche_spiegate.fail.regola": "A deploy counts as failed if its status is \"failed\" or \"rolled back\", if within {ore} hours it is followed by an incident on the application, by a return to the previous version or by a hotfix (words: {parole}), or if it is linked by hand to an incident.",
  "metriche_spiegate.rest.conteggio": "{counted} incidents resolved out of {total} opened in the period: the median runs from detection to resolution",

  "metriche_spiegate.fonte.release": "releases declared by the pipeline",
  "metriche_spiegate.fonte.pipeline": "deploys sent by the pipeline",
  "metriche_spiegate.fonte.gitops": "GitOps deploys",
  "metriche_spiegate.fonte.manual": "deploys recorded by hand",
  "metriche_spiegate.motivo.status": "deploy failed or rolled back",
  "metriche_spiegate.motivo.incident": "incident right after",
  "metriche_spiegate.motivo.rollback": "return to the previous version",
  "metriche_spiegate.motivo.hotfix": "hotfix right after",
  "metriche_spiegate.motivo.linked": "linked by hand to an incident",
  "metriche_spiegate.incidenti.regia": "Regia incidents",
  "metriche_spiegate.incidenti.connector": "incidents read by a connector",

  "metriche_spiegate.manca.no_production_env": "No environment is marked as production: the four metrics only look at production. Mark the environment users run on (for example prod) as production.",
  "metriche_spiegate.manca.no_production_deploys": "No deploy to production in the period. Successful releases or deploys are needed, sent by the pipeline or read by the connectors, in a production environment.",
  "metriche_spiegate.manca.altri_ambienti": "There are deploys in other environments: see \"Deploys per environment\" below.",
  "metriche_spiegate.manca.senza_inizio": { one: "{count} deploy without a start is left out of the median.", other: "{count} deploys without a start are left out of the median." },
  "metriche_spiegate.manca.lead.auto": "A start needs one of these: commits that mention an item (for example HL-12), read by the repository connector; the check results of the same released commit (the pipeline sends check-runs and the release carries the commit); a change on the release created before the deploy.",
  "metriche_spiegate.manca.lead.commit": "The start is the first commit: commits that mention an item (for example HL-12) are needed, read by the repository connector.",
  "metriche_spiegate.manca.lead.check_run": "The start is the first check result: the pipeline must send the check-runs of the released commit, and the release must carry that commit.",
  "metriche_spiegate.manca.lead.change": "The start is when the change was created: the release must carry a change created before the deploy.",
  "metriche_spiegate.manca.lead.request": "The start is when the request was created: the release change must be linked to a request.",
  "metriche_spiegate.manca.no_incidents": "No incident in the period. Time to restore comes from incidents linked to an application or an asset (\"impacts\" relation), with detection and resolution, or from those read by a connector and confirmed. Fix deploys don't count here: they weigh on the failure rate.",
  "metriche_spiegate.manca.no_incidents_servizio": "Time to restore is not computed for a single service: incidents are linked to applications and assets.",
  "metriche_spiegate.manca.open_incidents": { one: "{count} incident in the period, not resolved yet: the time is computed on resolution.", other: "{count} incidents in the period, none resolved yet: the time is computed on resolution." },

  "metriche_spiegate.ambienti.titolo": "Deploys per environment",
  "metriche_spiegate.ambienti.aiuto": "Successful deploys in the period, per environment. Extra information: the four metrics only look at production.",
  "metriche_spiegate.ambienti.nessuno": "No successful deploy in the period, in any environment.",
  "metriche_spiegate.ambienti.ambiente": "Environment",
  "metriche_spiegate.ambienti.deploy": "Deploys",
  "metriche_spiegate.ambienti.servizi": "Services",
  "metriche_spiegate.ambienti.produzione": "production",
  "metriche_spiegate.ambienti.a_settimana": "{n} a week",
} satisfies Source;
