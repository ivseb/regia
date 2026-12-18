// Traduzione inglese di it/testing-plans.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/testing-plans";

export default {
  "testing.plans.piano.cartelle":
    'There is no "New plan": the plan is the folders. Create a folder for each plan (for example one per release or per application) and put the cases in it.',
  "testing.plans.piano.soloLettura":
    'Here you can only browse: creating cases and folders takes the "Test manager" role; running tests, in Cycles, the "Tester" role.',
  "testing.plans.piano.soloScrittura":
    'Creating cases and folders takes the "Test manager" role. Tests are run in Cycles.',
  "testing.plans.cicli.soloLettura":
    'Here you can only browse: running tests takes the "Tester" role, creating a cycle the "Test manager" role.',
  "testing.plans.cicli.soloNuovo": 'Creating a cycle takes the "Test manager" role.',
  "testing.plans.concede": "Roles are granted by {nomi}.",
} satisfies Translation<typeof it>;
