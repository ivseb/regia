// Traduzione inglese di it/configHub-import.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/configHub-import";

export default {
  "configHub.import.denied": "With your permissions there is nothing you can import here. This is who can:",
  "configHub.import.who.work": "whoever administers the organization",
  "configHub.import.who.applications": "whoever manages the application catalog",
  "configHub.import.who.costs": "whoever manages finance",
  "configHub.import.who.organization": "whoever manages finance",
  "configHub.import.ask": "If you need it, ask whoever administers the organization for the permission.",
} satisfies Translation<typeof it>;
