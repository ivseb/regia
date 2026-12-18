// Traduzione inglese di it/work-minor-fixes.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/work-minor-fixes";

export default {
  "work.minori.bia.senzaCapability":
    "There are critical applications but no capabilities: the BIA is done on capabilities, so it cannot be started yet. Create the capabilities first and link the applications.",
  "work.minori.bia.creaCapability": "Create capabilities in Architecture",

  "work.minori.tempo.senzaTariffa": "no rate",
  "work.minori.tempo.parteSenzaTariffa": "+ {hours} no rate",
  "work.minori.tempo.senzaTariffaAiuto":
    "{hours} have no valid rate, so they have no cost. Rates are set in Finance, “Rates” tab (finance permission required).",

  "work.minori.accessi.progressChiusa":
    "{done} of {total} decided by people; {auto} undecided, settled by the campaign rule",
  "work.minori.accessi.esitiChiusa":
    "{keep} confirmed, {revoke} revoked; undecided: {autoKeep} kept and {autoRevoke} revoked at closing; {open} revocations still to complete",
  "work.minori.accessi.bozzaTitolo": "What will be reviewed",
  "work.minori.accessi.bozzaVoci": "At launch an item is prepared for each of these:",
  "work.minori.accessi.bozzaNessunaVoce": "No items chosen: the campaign has nothing to review.",
  "work.minori.accessi.bozzaSoloRuoli": "Only these roles: {roles}.",
  "work.minori.accessi.bozzaTuttiRuoli": "All roles.",
  "work.minori.accessi.bozzaSoloGruppi": "Only these groups: {groups}.",
  "work.minori.accessi.bozzaTuttiGruppi": "All groups.",
  "work.minori.accessi.bozzaApplicazioni": {
    one: "The accounts of {count} application are reviewed:",
    other: "The accounts of {count} applications are reviewed:",
  },
  "work.minori.accessi.bozzaNessunaApp": "No application chosen: the campaign has nothing to review.",
  "work.minori.accessi.bozzaRevisori": "Default reviewer: {name}.",
  "work.minori.accessi.bozzaRegola": "Items not decided at closing: {rule}.",

  "work.minori.sostituti.fineData": "The substitute decides until {date}, included.",
  "work.minori.sostituti.scadenza":
    "Then the substitution ends by itself: the substitute no longer sees your approvals in “To do” and can no longer decide. Your approvals never left you, so there is nothing to take back. Decisions already made stay valid and in the history.",
  "work.minori.sostituti.scadenzaAltro":
    "Then the substitution ends by itself: the substitute no longer sees {name}'s approvals in “To do” and can no longer decide. The approvals never left {name}. Decisions already made stay valid and in the history.",
  "work.minori.sostituti.fineRiga": "Decides until {date}, included",
  "work.minori.sostituti.fineRigaInCorso": "Ends on {date} (included)",
} satisfies Translation<typeof it>;
