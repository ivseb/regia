// Case run: linking or detaching a step's bug; a finished run cannot be edited.
import type { Translation } from "../types";
import type it from "../it/testing-bug-collega";

export default {
  "testing.run.linkBug": "Link an existing bug",
  "testing.run.linkBugPick": "Bug to link",
  "testing.run.linkBugNone": "Search for a bug",
  "testing.run.linkBugGo": "Link",
  "testing.run.linkBugCancel": "Cancel",
  "testing.run.unlinkBug": "Detach",
  "testing.run.lockedNote": "A finished run cannot be edited, because it serves as evidence.",
  "testing.run.lockedFix": "To correct it, run the case again from the cycle.",
  "testing.run.lockedBugs":
    "Bugs on failed steps can still be created, linked or detached: they do not change the result.",
} satisfies Translation<typeof it>;
