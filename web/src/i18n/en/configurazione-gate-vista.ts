import type { Translation } from "../types";
import type it from "../it/configurazione-gate-vista";

export default {
  "configurazione.gatevista.titolo": "Production gate: what it checks",
  "configurazione.gatevista.intro":
    "What decides whether a release goes through, in one place. Read it here; to change a part, open its page.",
  "configurazione.gatevista.regole": "Gate rules · {env}",
  "configurazione.gatevista.modificaQui": "Edit below",
  "configurazione.gatevista.pipeline": "Pipeline checks, by application class",
  "configurazione.gatevista.modificaPipeline": "Edit the pipeline policy",
  "configurazione.gatevista.vulnerabilita": "Vulnerabilities: threshold and deadlines",
  "configurazione.gatevista.modificaVuln": "Edit the deadlines",
  "configurazione.gatevista.approva": "Who approves overrides",
  "configurazione.gatevista.carico": "Loading…",
  "configurazione.gatevista.nonVisibile": "You are not allowed to see this part: whoever configures it answers for it.",
  "configurazione.gatevista.nessunAmbiente": "No environment has rules yet: the gate lets everything through.",
  "configurazione.gatevista.senzaRegole": '{env} has no rules of its own: those of "All the others" apply, if any.',
  "configurazione.gatevista.modoGate": "how the gate behaves",
  "configurazione.gatevista.proposta": "Starting proposal: it does not apply until the pipeline policy is saved.",
  "configurazione.gatevista.nessuno": "none",
  "configurazione.gatevista.nessunaScadenza": "no deadline",
  "configurazione.gatevista.giorni": { one: "{count} day", other: "{count} days" },
  "configurazione.gatevista.giorniDa": "{a} to {b} days",
  "configurazione.gatevista.scadenzeDefault":
    "Deadlines to close CVEs (starting values, never customised), depending on the application's criticality:",
  "configurazione.gatevista.scadenze": "Deadlines to close CVEs, depending on the application's criticality:",
  "configurazione.gatevista.sev.critical": "critical",
  "configurazione.gatevista.sev.high": "high",
  "configurazione.gatevista.sev.medium": "medium",
  "configurazione.gatevista.sev.low": "low",
  "configurazione.gatevista.overrideNo": "Overrides are off on this environment: a block cannot be overridden.",
  "configurazione.gatevista.approvano": "Approving, in sequence: {nomi}.",
  "configurazione.gatevista.nessunApprovatore":
    "Nobody is set: until you choose who approves, no override can be requested.",
  "configurazione.gatevista.durata": {
    one: "An override lasts at most {count} hour.",
    other: "An override lasts at most {count} hours.",
  },

  "configurazione.gatevers.titolo": "Rule versions",
  "configurazione.gatevers.vuoto": "No earlier version: the rules have never been changed.",
  "configurazione.gatevers.tolta": "rules removed by {who} on {when}",
  "configurazione.gatevers.override": "overrides: {stato}",
  "configurazione.gatevers.tornaQuesta": "Go back to this one",
  "configurazione.gatevers.produzione": "production",
  "configurazione.gatevers.overrideOn": "allowed, at most {count} hours",
  "configurazione.gatevers.overrideOff": "not allowed",
  "configurazione.gatevers.modoRiga": 'mode "{mode}"',
  "configurazione.gatevers.nessunaRegola": "no rules",
  "configurazione.gatevers.tocca": {
    zero: "Affects no application with running installations.",
    one: "Affects {count} application with running installations.",
    other: "Affects {count} applications with running installations.",
  },
  "configurazione.gatevers.toccaJolly": {
    zero: "Applies to environments without rules of their own: no application today.",
    one: "Applies to environments without rules of their own: {count} application today.",
    other: "Applies to environments without rules of their own: {count} applications today.",
  },
} satisfies Translation<typeof it>;
