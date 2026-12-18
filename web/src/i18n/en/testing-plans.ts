// Traduzione inglese di it/testing-plans.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/testing-plans";

export default {
  "testing.plans.piano.folders":
    'There is no "New plan": the plan is the folders. Create a folder for each plan (for example one per release or per application) and put the cases in it.',
  "testing.plans.piano.viewOnly":
    'Here you can only browse: creating cases and folders takes the "Test manager" role; running tests, in Cycles, the "Tester" role.',
  "testing.plans.piano.writeOnly": 'Creating cases and folders takes the "Test manager" role. Tests are run in Cycles.',
  "testing.plans.cicli.viewOnly":
    'Here you can only browse: running tests takes the "Tester" role, creating a cycle the "Test manager" role.',
  "testing.plans.cicli.onlyNew": 'Creating a cycle takes the "Test manager" role.',
  "testing.plans.concede": "Roles are granted by {nomi}.",
} satisfies Translation<typeof it>;
