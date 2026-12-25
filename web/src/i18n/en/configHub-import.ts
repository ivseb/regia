// Traduzione inglese di it/configHub-import.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/configHub-import";

export default {
  "configHub.import.denied": "With your permissions there is nothing you can import here. This is who can:",
  "configHub.import.who.work": "whoever administers the organization",
  "configHub.import.who.applications": "whoever manages the application catalog",
  "configHub.import.who.costs": "whoever manages finance",
  "configHub.import.who.organization": "whoever manages finance",
  "configHub.import.who.groups": "whoever administers the organization",
  "configHub.import.kind.groups": "Groups",
  "configHub.import.help.groups":
    "One group per row. Write roles by name, separated by a comma. Fill in only one column between corporate group and department, or none if you choose people by hand.",
  "configHub.import.sampleGroup": "Sample group",
  "configHub.import.sampleGroupUnit": "Group of a department",
  "configHub.import.ask": "If you need it, ask whoever administers the organization for the permission.",
} satisfies Translation<typeof it>;
