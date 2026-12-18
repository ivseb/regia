// Release gate where the work happens: panel of the application, the request and the change, trial by version and
// time, and the decisions page (pages/GatePanel.tsx, pages/DecisioniGate.tsx).
import type { Translation } from "../types";
import type it from "../it/gate-pannello";

export default {
  "gate.pannello.introChange":
    "For each version linked to this change and each environment with rules: what the gate would answer {now}, and what it actually answered to the latest calls.",
  "gate.pannello.adesso": "now",
  "gate.pannello.nessunaVersione":
    "No version is linked to this change yet. It shows up when a planned release or a deployment cites it.",
  "gate.pannello.fonte.planned": "planned release",
  "gate.pannello.fonte.plannedOn": "planned release for {date}",
  "gate.pannello.fonte.deployed": "running",
  "gate.pannello.fonte.last_decision": "pipeline's latest request",
  "gate.pannello.fonte.change": "version of the change",
  "gate.pannello.versione": "version {version}",
  "gate.pannello.senzaVersione": "no version",
  "gate.pannello.change": "change {number}",
  "gate.pannello.mostraMotivi": "Show the reasons",
  "gate.pannello.nonSo":
    "I don't know which version to check in {env}: no planned release, no deployment and no pipeline request. Enter the version and the change.",

  "gate.pannello.installataSenza":
    "This version is already installed in {env}: it is not evaluated now. The pipeline did not ask the gate before installing it, so there is no recorded decision. For another case use the test below.",
  "gate.pannello.lead.pass": "Cleared.",
  "gate.pannello.lead.warn": "Cleared with warnings.",
  "gate.pannello.lead.fail": "Blocked.",
  "gate.pannello.lead.override": "Cleared with an approved override.",
  "gate.pannello.resto.tutteOk": "All rules are met.",
  "gate.pannello.resto.avvisi": { one: "1 warning: {first}", other: "{count} warnings: {first}" },
  "gate.pannello.resto.nonSoddisfatte": { one: "1 rule not met: {first}", other: "{count} rules not met: {first}" },
  "gate.pannello.resto.soloAvviso": {
    one: "1 rule not met, but this environment's gate only warns and does not block: {first}",
    other: "{count} rules not met, but this environment's gate only warns and does not block: {first}",
  },
  "gate.pannello.resto.override": { one: "1 rule overridden: {first}", other: "{count} rules overridden: {first}" },

  "gate.prova.apri": "Try another version, date and time",
  "gate.prova.chiudi": "Close the trial",
  "gate.prova.titolo": "Try for",
  "gate.prova.versione": "Version",
  "gate.prova.change": "Change",
  "gate.prova.changeEsempio": "CHG-8",
  "gate.prova.quando": "Date and time",
  "gate.prova.quandoAiuto": "Empty: now. The release window is checked at that time.",
  "gate.prova.vai": "Try",
  "gate.prova.inCorso": "Trying…",
  "gate.prova.risultato": "Result for {version}, {when}",
  "gate.prova.versioneObbligatoria": "Enter the version or the change.",
  "gate.prova.adesso": "now",
  "gate.prova.overridePendente": "An override for this environment is already waiting for approval.",

  "gate.decisioni.titolo": "Gate decisions",
  "gate.decisioni.intro":
    "What the gate answered to the pipeline. At the top the blocks still open, that is the versions whose latest answer is “blocked”; below all the others, one row per release.",
  "gate.decisioni.bloccati": "Open blocks",
  "gate.decisioni.nessunBlocco": "No open block: the gate's latest answer to every release is not “blocked”.",
  "gate.decisioni.altre": "Other decisions",
  "gate.decisioni.nessuna": "The pipeline has not asked the gate yet.",
  "gate.decisioni.vaiPannello": "Gate decisions: open blocks and history",
  "gate.decisioni.tutte": "All gate decisions",
  "gate.decisioni.nota.arrivata": "The version reached {env} anyway: the pipeline did not wait for the gate's answer.",
  "gate.decisioni.nota.avviso": "The gate of {env} only warns: it does not block, the version can go out.",
  "gate.decisioni.nota.override": "Blocked, then overridden with an approved override.",
  "gate.decisioni.nota.poiPassata": "Blocked, then cleared on a new request ({when}).",
  "gate.decisioni.conteggio": { one: "{count} open block", other: "{count} open blocks" },
} satisfies Translation<typeof it>;
