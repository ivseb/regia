// Traduzione inglese di it/configHub-discovery.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/configHub-discovery";

export default {
  "configHub.indice.e.discovery.t": "Discovery",
  "configHub.indice.e.discovery.d": "Who can create a Discovery and which code can be read besides applications.",
  "configHub.indice.e.discovery.k": "discovery who can create analysts repository code github",
  "configHub.discovery.path": "Settings · Discovery",
  "configHub.discovery.open": "Discovery settings",
  "configHub.discovery.intro":
    "Discovery works as soon as you turn it on: nothing here is mandatory. Administrators can always create one and see everybody else's.",
  "configHub.discovery.who": "Who can create a Discovery",
  "configHub.discovery.mode.requests": "Anyone who can open a request",
  "configHub.discovery.mode.requests.d":
    "People with a need can understand it better first. You don't have to choose anyone.",
  "configHub.discovery.mode.chosen": "Only the ones I choose",
  "configHub.discovery.mode.chosen.d": "Groups, departments or single people. Whoever is invited takes part anyway.",
  "configHub.discovery.chosen.empty": "You haven't chosen anyone yet.",
  "configHub.discovery.nobody": "This way only administrators can create a Discovery.",
  "configHub.discovery.kind": "What to add",
  "configHub.discovery.kind.member": "Person",
  "configHub.discovery.kind.group": "Group",
  "configHub.discovery.kind.unit": "Department",
  "configHub.discovery.pick": "Who can create",
  "configHub.discovery.add": "Add",
  "configHub.discovery.remove": "Remove",
  "configHub.discovery.removeNamed": "Remove {name}",
  "configHub.discovery.code": "Code that isn't linked to an application",
  "configHub.discovery.code.d":
    "Discovery already reads the code of the applications linked in Architecture, if the person can see them. Add only the exceptions here: administrators can read them.",
  "configHub.discovery.code.list": "GitHub repositories, one per line",
  "configHub.discovery.code.how":
    "Write organisation/repository if it is already linked to DevSecOps. If it is public paste its address, for example https://github.com/organisation/repository.",
  "configHub.discovery.save": "Save",
  "configHub.discovery.saved": "Saved.",
} satisfies Translation<typeof it>;
