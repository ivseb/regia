// Traduzione inglese di it/work-releases.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/work-releases";

export default {
  "work.elementsections.h.commitClosed": "closed by commit {sha} ({keyword}): phase {to}",
  "work.elementsections.h.commitCloseSkipped":
    "commit {sha} asks to close it ({keyword}), but the process does not allow moving to the final phase",
  "work.elementsections.h.commitCloseAmbiguous":
    "commit {sha} asks to close it ({keyword}), but more than one final phase is possible: choose by hand",
} satisfies Translation<typeof it>;
