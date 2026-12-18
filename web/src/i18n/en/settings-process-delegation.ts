// Traduzione inglese di it/settings-process-delegation.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/settings-process-delegation";

export default {
  "settings.homeSetup.ingresso":
    "The steps to set up the organization, with what is missing and what does not add up. For new and already active organizations.",
  "settings.homeSetup.step.spaces.title": "Workspaces",
  "settings.homeSetup.step.spaces.text":
    "The containers for requests, work and documents. Each workspace has an owner.",
  "settings.homeSetup.step.spaces.done": {
    one: "{count} workspace, with its owner.",
    other: "{count} workspaces, each with its owner.",
  },
  "settings.homeSetup.step.spaces.todo": "There is no workspace yet, or one still has no owner.",
  "settings.homeSetup.step.assessments.title": "Reviews and approvals",
  "settings.homeSetup.step.assessments.text":
    "Who reviews and who approves, and when it applies. Reviews open from process rules; approvals from phase changes.",
  "settings.homeSetup.step.assessments.done": "Reviews and approvals have been defined, or brought in by a template.",
  "settings.homeSetup.step.assessments.todo": "No reviews or approval rules yet: define them or apply a template.",

  "settings.processDelegation.senzaDelega.titolo": "You need the Processes delegation",
  "settings.processDelegation.senzaDelega.testo":
    "Processes are seen and edited by whoever has the delegation for the Processes area, or for a single process. Ask {nomi}: it is assigned in Configuration → People → Owners.",
} satisfies Translation<typeof it>;
