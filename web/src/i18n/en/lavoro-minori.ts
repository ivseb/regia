import type { Translation } from "../types";
import type it from "../it/lavoro-minori";

export default {
  "lavoro.minori.bia.senzaCapability":
    "There are critical applications but no capabilities: the BIA is done on capabilities, so it cannot be started yet. Create the capabilities first and link the applications.",
  "lavoro.minori.bia.creaCapability": "Create capabilities in Architecture",

  "lavoro.minori.tempo.senzaTariffa": "no rate",
  "lavoro.minori.tempo.parteSenzaTariffa": "+ {hours} no rate",
  "lavoro.minori.tempo.senzaTariffaAiuto":
    "{hours} have no valid rate, so they have no cost. Rates are set in Finance, “Rates” tab (finance permission required).",

  "lavoro.minori.accessi.progressChiusa":
    "{done} of {total} decided by people; {auto} undecided, settled by the campaign rule",
  "lavoro.minori.accessi.esitiChiusa":
    "{keep} confirmed, {revoke} revoked; undecided: {autoKeep} kept and {autoRevoke} revoked at closing; {open} revocations still to complete",
  "lavoro.minori.accessi.bozzaTitolo": "What will be reviewed",
  "lavoro.minori.accessi.bozzaVoci": "At launch an item is prepared for each of these:",
  "lavoro.minori.accessi.bozzaNessunaVoce": "No items chosen: the campaign has nothing to review.",
  "lavoro.minori.accessi.bozzaSoloRuoli": "Only these roles: {roles}.",
  "lavoro.minori.accessi.bozzaTuttiRuoli": "All roles.",
  "lavoro.minori.accessi.bozzaSoloGruppi": "Only these groups: {groups}.",
  "lavoro.minori.accessi.bozzaTuttiGruppi": "All groups.",
  "lavoro.minori.accessi.bozzaApplicazioni": {
    one: "The accounts of {count} application are reviewed:",
    other: "The accounts of {count} applications are reviewed:",
  },
  "lavoro.minori.accessi.bozzaNessunaApp": "No application chosen: the campaign has nothing to review.",
  "lavoro.minori.accessi.bozzaRevisori": "Default reviewer: {name}.",
  "lavoro.minori.accessi.bozzaRegola": "Items not decided at closing: {rule}.",

  "lavoro.minori.sostituti.fineData": "The substitute decides until {date}, included.",
  "lavoro.minori.sostituti.scadenza":
    "Then the substitution ends by itself: the substitute no longer sees your approvals in “To do” and can no longer decide. Your approvals never left you, so there is nothing to take back. Decisions already made stay valid and in the history.",
  "lavoro.minori.sostituti.scadenzaAltro":
    "Then the substitution ends by itself: the substitute no longer sees {name}'s approvals in “To do” and can no longer decide. The approvals never left {name}. Decisions already made stay valid and in the history.",
  "lavoro.minori.sostituti.fineRiga": "Decides until {date}, included",
  "lavoro.minori.sostituti.fineRigaInCorso": "Ends on {date} (included)",
} satisfies Translation<typeof it>;
