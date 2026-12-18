// Traduzione inglese di it/owners-config.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/owners-config";

export default {
  "owners.config.tutta.approvals":
    '"Whole area" gives power over every approval flow, including future ones: requests, projects, budgets, waivers, gates and the others.',
  "owners.config.tutta.generico": '"Whole area" gives power over every object of the area, including future ones.',
  "owners.config.tutta.oggi": "Today it covers: {list}.",
  "owners.config.tutta.suggerimento": 'If one object is enough, choose "A single object".',
} satisfies Translation<typeof it>;
