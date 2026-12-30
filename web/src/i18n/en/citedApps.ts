import type { Translation } from "../types";
import type it from "../it/citedApps";

export default {
  "citedApps.title": "The other applications mentioned in the document",
  "citedApps.titleAll": "The applications mentioned in the document",
  "citedApps.effect.new": "to be created",
  "citedApps.effect.change": "to be changed",
  "citedApps.effect.unsure": "to be clarified",
  "citedApps.same": "Staying as they are",
  "citedApps.missing": "not in Architecture yet",
  "citedApps.noTeam": "no team",
  "citedApps.register": "Register it in Architecture",
  "citedApps.registerNamed": "Register {name} in Architecture",
  "citedApps.registerWho": "Registering them takes someone who manages Architecture.",
  "citedApps.registerName": "Application name",
  "citedApps.registerHint":
    "It starts with the name and the sentence from the document: the rest is completed in Architecture.",
  "citedApps.registerDo": "Register",
  "citedApps.known": "It already exists",
  "citedApps.knownNamed": "{name} is already in Architecture",
  "citedApps.knownPick": "Which application it is",
  "citedApps.knownDo": "Link",
  "citedApps.check": "Ask for a check",
  "citedApps.checkNamed": "Ask for a check on {name}",
  "citedApps.checkWhat": "What needs checking",
  "citedApps.checkHint": "It goes to the team in charge of the application. It does not become work in the project.",
  "citedApps.checkDo": "Ask",
  "citedApps.drop": "Not relevant",
  "citedApps.dropNamed": "{name} is not relevant: remove it from the list",
  "citedApps.cancel": "Cancel",
} satisfies Translation<typeof it>;
