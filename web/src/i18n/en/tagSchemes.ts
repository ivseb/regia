// Traduzione inglese di it/tagSchemes.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/tagSchemes";

export default {
  "tagSchemes.title": "Which tag is the release?",
  "tagSchemes.intro":
    "These repositories publish more than one tag per version, for example the chart's and the application's. If they all count as releases, the DORA metrics count them twice.",
  "tagSchemes.question": "{repo}: which tag scheme is the real release?",
  "tagSchemes.scheme": {
    one: "{count} recent tag: {examples}",
    other: "{count} recent tags, for example {examples}",
  },
  "tagSchemes.all": "All of them: every tag is a release",
  "tagSchemes.save": "Save",
  "tagSchemes.note":
    "The choice goes into the integration's pipeline profile (the repository's tag_filter) and can be changed there.",
  "tagSchemes.saved": "Saved in the profile «{profile}», version {version}.",
  "tagSchemes.savedNew": "Created the profile «{profile}» and linked it to the integration.",
  "tagSchemes.pruned": {
    one: "Removed {count} already imported release of the other scheme.",
    other: "Removed {count} already imported releases of the other schemes.",
  },
} satisfies Translation<typeof it>;
