// Traduzione inglese di it/settings-gate-overview.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/settings-gate-overview";

export default {
  "settings.gatevista.titolo": "Production gate: what it checks",
  "settings.gatevista.intro":
    "What decides whether a release goes through, in one place. Read it here; to change a part, open its page.",
  "settings.gatevista.regole": "Gate rules · {env}",
  "settings.gatevista.modificaQui": "Edit below",
  "settings.gatevista.pipeline": "Pipeline checks, by application class",
  "settings.gatevista.modificaPipeline": "Edit the pipeline policy",
  "settings.gatevista.vulnerabilita": "Vulnerabilities: threshold and deadlines",
  "settings.gatevista.modificaVuln": "Edit the deadlines",
  "settings.gatevista.approva": "Who approves overrides",
  "settings.gatevista.carico": "Loading…",
  "settings.gatevista.nonVisibile": "You are not allowed to see this part: whoever configures it answers for it.",
  "settings.gatevista.nessunAmbiente": "No environment has rules yet: the gate lets everything through.",
  "settings.gatevista.senzaRegole": '{env} has no rules of its own: those of "All the others" apply, if any.',
  "settings.gatevista.modoGate": "how the gate behaves",
  "settings.gatevista.proposta": "Starting proposal: it does not apply until the pipeline policy is saved.",
  "settings.gatevista.nessuno": "none",
  "settings.gatevista.nessunaScadenza": "no deadline",
  "settings.gatevista.giorni": { one: "{count} day", other: "{count} days" },
  "settings.gatevista.giorniDa": "{a} to {b} days",
  "settings.gatevista.scadenzeDefault":
    "Deadlines to close CVEs (starting values, never customised), depending on the application's criticality:",
  "settings.gatevista.scadenze": "Deadlines to close CVEs, depending on the application's criticality:",
  "settings.gatevista.sev.critical": "critical",
  "settings.gatevista.sev.high": "high",
  "settings.gatevista.sev.medium": "medium",
  "settings.gatevista.sev.low": "low",
  "settings.gatevista.overrideNo": "Overrides are off on this environment: a block cannot be overridden.",
  "settings.gatevista.approvano": "Approving, in sequence: {nomi}.",
  "settings.gatevista.nessunApprovatore": "Nobody is set: until you choose who approves, no override can be requested.",
  "settings.gatevista.durata": {
    one: "An override lasts at most {count} hour.",
    other: "An override lasts at most {count} hours.",
  },

  "settings.gatevers.titolo": "Rule versions",
  "settings.gatevers.vuoto": "No earlier version: the rules have never been changed.",
  "settings.gatevers.tolta": "rules removed by {who} on {when}",
  "settings.gatevers.override": "overrides: {stato}",
  "settings.gatevers.tornaQuesta": "Go back to this one",
  "settings.gatevers.produzione": "production",
  "settings.gatevers.overrideOn": "allowed, at most {count} hours",
  "settings.gatevers.overrideOff": "not allowed",
  "settings.gatevers.modoRiga": 'mode "{mode}"',
  "settings.gatevers.nessunaRegola": "no rules",
  "settings.gatevers.tocca": {
    zero: "Affects no application with running installations.",
    one: "Affects {count} application with running installations.",
    other: "Affects {count} applications with running installations.",
  },
  "settings.gatevers.toccaJolly": {
    zero: "Applies to environments without rules of their own: no application today.",
    one: "Applies to environments without rules of their own: {count} application today.",
    other: "Applies to environments without rules of their own: {count} applications today.",
  },
} satisfies Translation<typeof it>;
