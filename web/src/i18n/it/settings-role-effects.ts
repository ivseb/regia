// Conferme di ruoli e gruppi: chi perde che cosa.
import type { Source } from "../types";

export default {
  "settings.roleEffects.question": "Eliminare il ruolo «{name}»? Non si può annullare.",
  "settings.roleEffects.confirm": "Togli",
  "settings.roleEffects.nobody": "Oggi non ce l'ha nessuno.",
  "settings.roleEffects.people": {
    one: "1 persona perde questo ruolo e ciò che le permette di fare.",
    other: "{count} persone perdono questo ruolo e ciò che permette loro di fare.",
  },
  "settings.roleEffects.units": {
    one: "L'unità {names} non darà più un ruolo a chi ne fa parte.",
    other: "{count} unità non daranno più un ruolo a chi ne fa parte: {names}.",
  },
  "settings.roleEffects.leaveQuestion": "Togliere {name} dal gruppo «{group}»?",
  "settings.roleEffects.leaveGroup": {
    one: "{name} perde il ruolo che ha grazie al gruppo: {roles}.",
    other: "{name} perde i ruoli che ha grazie al gruppo: {roles}.",
  },
  "settings.roleEffects.unassignQuestion": "Togliere il ruolo «{role}» a {name}?",
  "settings.roleEffects.stillFromGroup": "{name} lo mantiene comunque, perché è nel gruppo {groups}.",
  "settings.roleEffects.groupLoses": {
    one: "1 persona del gruppo perde il ruolo «{role}».",
    other: "{count} persone del gruppo perdono il ruolo «{role}».",
  },
} satisfies Source;
