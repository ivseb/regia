// Configuration index entry for the application criticality names (see it/casa-criticita.ts).
import type { Translation } from "../types";
import type it from "../it/casa-criticita";

export default {
  "casa.indice.e.criticita.t": "Applications: criticality names",
  "casa.indice.e.criticita.d":
    "What your company calls the application criticality levels (for example Tier 1, Tier 2).",
  "casa.indice.e.criticita.k": "applications criticality levels tier classes names labels catalogue",
} satisfies Translation<typeof it>;
