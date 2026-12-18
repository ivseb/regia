// Configuration → Applications: the criticality names chosen by the company (see it/configurazione-criticita.ts).
import type { Translation } from "../types";
import type it from "../it/configurazione-criticita";

export default {
  "configurazione.criticita.path": "configuration / applications",
  "configurazione.criticita.title": "Applications: criticality names",
  "configurazione.criticita.intro":
    "Applications have four criticality levels. Here you choose what your company calls them (for example “Tier 1”, “Tier 2”): the new names appear everywhere in place of the system ones.",
  "configurazione.criticita.forbidden": "To change the names you need to be able to manage the architecture catalogue.",
  "configurazione.criticita.names": "Names",
  "configurazione.criticita.systemValue": "System level",
  "configurazione.criticita.nameFor": "Company name for {name}",
  "configurazione.criticita.hint":
    "Leave empty to keep the system name. Vulnerability fix times and rules keep using the system levels: only the name you read changes.",
  "configurazione.criticita.saved": "Names saved.",
} satisfies Translation<typeof it>;
