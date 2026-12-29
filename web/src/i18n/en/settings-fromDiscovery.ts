// I pezzi del documento di una Discovery che compilano un campo della richiesta.
import type it from "../it/settings-fromDiscovery";
import type { Translation } from "../types";

export default {
  "settings.fromDiscovery.title": "Filled in from a Discovery",
  "settings.fromDiscovery.hint":
    "For request fields: when the request comes from a Discovery document, the parts you choose arrive here.",
  "settings.fromDiscovery.why": "Why",
  "settings.fromDiscovery.asked": "What is asked for",
  "settings.fromDiscovery.beyond": "What else is needed",
  "settings.fromDiscovery.inside": "What is included",
  "settings.fromDiscovery.outside": "What is left out",
  "settings.fromDiscovery.apps": "Applications affected",
  "settings.fromDiscovery.areas": "Areas involved",
  "settings.fromDiscovery.settled": "What is already settled",
  "settings.fromDiscovery.times": "Time and cost",
  "settings.fromDiscovery.later": "To clarify in the project",
  "settings.fromDiscovery.goals": "What we expect",
} satisfies Translation<typeof it>;
