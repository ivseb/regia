// Traduzione inglese di it/organization-unit-effects.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/organization-unit-effects";

export default {
  "organization.unitEffects.archive.question": "Archive “{name}”?",
  "organization.unitEffects.archive.blocked": {
    one: "To archive it, first archive or move the unit below it: {names}.",
    other: "To archive it, first archive or move the {count} units below it: {names}.",
  },
  "organization.unitEffects.archive.people": {
    one: "The person in it loses the access they have through this unit.",
    other: "The {count} people in it lose the access they have through this unit.",
  },
  "organization.unitEffects.archive.manager": "{name} is the manager and won't lead it while it's archived.",
  "organization.unitEffects.archive.work": {
    one: "1 piece of work still open stays assigned to this unit.",
    other: "{count} pieces of work still open stay assigned to this unit.",
  },
  "organization.unitEffects.archive.budget": "Its budget of {amount} ({period}) stays assigned to it.",
  "organization.unitEffects.archive.restore": "You can restore it at any time.",
  "organization.unitEffects.remove.question": "Remove {name} from “{unit}”?",
  "organization.unitEffects.remove.manager": "{name} is the manager: “{unit}” has none until you choose another.",
} satisfies Translation<typeof it>;
