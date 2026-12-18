// Traduzione inglese di it/settings-criticality.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/settings-criticality";

export default {
  "settings.criticita.path": "configuration / applications",
  "settings.criticita.title": "Applications: criticality names",
  "settings.criticita.intro":
    "Applications have four criticality levels. Here you choose what your company calls them (for example “Tier 1”, “Tier 2”): the new names appear everywhere in place of the system ones.",
  "settings.criticita.forbidden": "To change the names you need to be able to manage the architecture catalogue.",
  "settings.criticita.names": "Names",
  "settings.criticita.systemValue": "System level",
  "settings.criticita.nameFor": "Company name for {name}",
  "settings.criticita.hint":
    "Leave empty to keep the system name. Vulnerability fix times and rules keep using the system levels: only the name you read changes.",
  "settings.criticita.saved": "Names saved.",
} satisfies Translation<typeof it>;
