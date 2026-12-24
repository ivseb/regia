// Traduzione inglese di it/gate-panel.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/gate-panel";

export default {
  "gate.panel.introChange":
    "For each version linked to this change and each environment with rules: what the gate would answer {now}, and what it actually answered to the latest calls.",
  "gate.panel.now": "now",
  "gate.panel.nessunaVersione":
    "No version is linked to this change yet. It shows up when a planned release or a deployment cites it.",
  "gate.panel.fonte.planned": "planned release",
  "gate.panel.fonte.plannedOn": "planned release for {date}",
  "gate.panel.fonte.deployed": "running",
  "gate.panel.fonte.last_decision": "pipeline's latest request",
  "gate.panel.fonte.change": "version of the change",
  "gate.panel.versione": "version {version}",
  "gate.panel.senzaVersione": "no version",
  "gate.panel.change": "change {number}",
  "gate.panel.showReasons": "Show the reasons",
  "gate.panel.nonSo":
    "I don't know which version to check in {env}: no planned release, no deployment and no pipeline request. Enter the version and the change.",

  "gate.panel.installedWithout":
    "This version is already installed in {env}: it is not evaluated now. The pipeline did not ask the gate before installing it, so there is no recorded decision. For another case use the test below.",
  "gate.panel.lead.pass": "Cleared.",
  "gate.panel.lead.warn": "Cleared with warnings.",
  "gate.panel.lead.fail": "Blocked.",
  "gate.panel.lead.override": "Cleared with an approved override.",
  "gate.panel.resto.allOk": "All rules are met.",
  "gate.panel.resto.avvisi": { one: "1 warning: {first}", other: "{count} warnings: {first}" },
  "gate.panel.resto.unmet": { one: "1 rule not met: {first}", other: "{count} rules not met: {first}" },
  "gate.panel.resto.warningOnly": {
    one: "1 rule not met, but this environment's gate only warns and does not block: {first}",
    other: "{count} rules not met, but this environment's gate only warns and does not block: {first}",
  },
  "gate.panel.resto.override": { one: "1 rule overridden: {first}", other: "{count} rules overridden: {first}" },

  "gate.prova.open": "Try another version, date and time",
  "gate.prova.close": "Close the trial",
  "gate.prova.titolo": "Try for",
  "gate.prova.versione": "Version",
  "gate.prova.change": "Change",
  "gate.prova.changeExample": "CHG-8",
  "gate.prova.quando": "Date and time",
  "gate.prova.whenHelp": "Empty: now. The release window is checked at that time.",
  "gate.prova.vai": "Try",
  "gate.prova.inProgress": "Trying…",
  "gate.prova.result": "Result for {version}, {when}",
  "gate.prova.versionRequired": "Enter the version or the change.",
  "gate.prova.now": "now",
  "gate.prova.overridePending": "An override for this environment is already waiting for approval.",

  "gate.decisioni.titolo": "Gate decisions",
  "gate.decisioni.intro":
    "What the gate answered to the pipeline. At the top the blocks still open, that is the versions whose latest answer is “blocked”; below all the others, one row per release.",
  "gate.decisioni.blocked_pl": "Open blocks",
  "gate.decisioni.noBlock": "No open block: the gate's latest answer to every release is not “blocked”.",
  "gate.decisioni.altre": "Other decisions",
  "gate.decisioni.search": "Search application, service, version or change",
  "gate.decisioni.noMatch": "No decision matches these words.",
  "gate.reason.detail": "Which ones",
  "gate.reason.others": "Also not met: {names}.",
  "gate.reason.warns": "Only warn: {names}.",
  "gate.reason.asked": "Asked by {who}, {when}",
  "gate.decisioni.nessuna": "The pipeline has not asked the gate yet.",
  "gate.decisioni.goToPanel": "Gate decisions: open blocks and history",
  "gate.decisioni.tutte": "All gate decisions",
  "gate.decisioni.nota.arrived": "The version reached {env} anyway: the pipeline did not wait for the gate's answer.",
  "gate.decisioni.nota.avviso": "The gate of {env} only warns: it does not block, the version can go out.",
  "gate.decisioni.nota.override": "Blocked, then overridden with an approved override.",
  "gate.decisioni.nota.thenPassed": "Blocked, then cleared on a new request ({when}).",
  "gate.decisioni.count": { one: "{count} open block", other: "{count} open blocks" },
} satisfies Translation<typeof it>;
