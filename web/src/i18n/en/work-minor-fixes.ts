// Traduzione inglese di it/work-minor-fixes.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/work-minor-fixes";

export default {
  "work.minori.bia.noCapability":
    "There are critical applications but no capabilities: the BIA is done on capabilities, so it cannot be started yet. Create the capabilities first and link the applications.",
  "work.minori.bia.creaCapability": "Create capabilities in Architecture",

  "work.minori.tempo.noRate": "no rate",
  "work.minori.tempo.partWithoutRate": "+ {hours} no rate",
  "work.minori.tempo.noRateHelp":
    "{hours} have no valid rate, so they have no cost. Rates are set in Finance, “Rates” tab (finance permission required).",

  "work.minori.logins.progressClosed":
    "{done} of {total} decided by people; {auto} undecided, settled by the campaign rule",
  "work.minori.logins.outcomesClosed":
    "{keep} confirmed, {revoke} revoked; undecided: {autoKeep} kept and {autoRevoke} revoked at closing; {open} revocations still to complete",
  "work.minori.logins.draftTitle": "What will be reviewed",
  "work.minori.logins.draftEntries": "At launch an item is prepared for each of these:",
  "work.minori.logins.draftNoEntry": "No items chosen: the campaign has nothing to review.",
  "work.minori.logins.draftRolesOnly": "Only these roles: {roles}.",
  "work.minori.logins.draftAllRoles": "All roles.",
  "work.minori.logins.draftGroupsOnly": "Only these groups: {groups}.",
  "work.minori.logins.draftAllGroups": "All groups.",
  "work.minori.logins.draftApplications": {
    one: "The accounts of {count} application are reviewed:",
    other: "The accounts of {count} applications are reviewed:",
  },
  "work.minori.logins.draftNoApp": "No application chosen: the campaign has nothing to review.",
  "work.minori.logins.draftReviewers": "Default reviewer: {name}.",
  "work.minori.logins.draftRule": "Items not decided at closing: {rule}.",

  "work.minori.sostituti.fineData": "The substitute decides until {date}, included.",
  "work.minori.sostituti.scadenza":
    "Then the substitution ends by itself: the substitute no longer sees your approvals in “To do” and can no longer decide. Your approvals never left you, so there is nothing to take back. Decisions already made stay valid and in the history.",
  "work.minori.sostituti.deadlineOther":
    "Then the substitution ends by itself: the substitute no longer sees {name}'s approvals in “To do” and can no longer decide. The approvals never left {name}. Decisions already made stay valid and in the history.",
  "work.minori.sostituti.endOfRow": "Decides until {date}, included",
  "work.minori.sostituti.endOfRowInProgress": "Ends on {date} (included)",
} satisfies Translation<typeof it>;
