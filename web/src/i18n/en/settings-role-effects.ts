// Traduzione inglese di it/settings-role-effects.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/settings-role-effects";

export default {
  "settings.roleEffects.question": "Delete the role “{name}”? This can't be undone.",
  "settings.roleEffects.confirm": "Remove",
  "settings.roleEffects.nobody": "Nobody has it today.",
  "settings.roleEffects.people": {
    one: "1 person loses this role and what it lets them do.",
    other: "{count} people lose this role and what it lets them do.",
  },
  "settings.roleEffects.units": {
    one: "The unit {names} will no longer give a role to its people.",
    other: "{count} units will no longer give a role to their people: {names}.",
  },
  "settings.roleEffects.leaveQuestion": "Remove {name} from the group “{group}”?",
  "settings.roleEffects.leaveGroup": {
    one: "{name} loses the role they have through the group: {roles}.",
    other: "{name} loses the roles they have through the group: {roles}.",
  },
  "settings.roleEffects.unassignQuestion": "Remove the role “{role}” from {name}?",
  "settings.roleEffects.stillFromGroup": "{name} keeps it anyway, through the group {groups}.",
  "settings.roleEffects.groupLoses": {
    one: "1 person in the group loses the role “{role}”.",
    other: "{count} people in the group lose the role “{role}”.",
  },
} satisfies Translation<typeof it>;
