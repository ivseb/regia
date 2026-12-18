// Traduzione inglese di it/whoApproves-all-or-one.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/whoApproves-all-or-one";

export default {
  "whoApproves.approva.modo.titolo": "Who must sign",
  "whoApproves.approva.modo.tutti": "Everyone must sign",
  "whoApproves.approva.modo.uno": "One is enough",
  "whoApproves.approva.modo.fraTutti": "Everyone must sign: {names}",
  "whoApproves.approva.modo.fraTuttiRuolo": "Everyone with this role must sign",
  "whoApproves.approva.modo.fraUnoRuolo": "One person with this role is enough",
  "whoApproves.approva.modo.fraUno": "One is enough from: {names}",
  "whoApproves.approva.gruppo.gruppi": "Groups",
  "whoApproves.approva.cambia.modoTutti": "Step {n} ({names}): now everyone must sign.",
  "whoApproves.approva.cambia.modoUno": "Step {n} ({names}): now one is enough.",
  "whoApproves.approva.cambia.passoVuoto.group": {
    one: "Step {n} ({name}) has nobody on {count} open item: add people to the group or pick another approver.",
    other: "Step {n} ({name}) has nobody on {count} open items: add people to the group or pick another approver.",
  },
  "whoApproves.approva.cambia.passoVuoto.body": {
    one: "Step {n} ({name}) has nobody on {count} open item: the body has no voting members.",
    other: "Step {n} ({name}) has nobody on {count} open items: the body has no voting members.",
  },
  "whoApproves.approva.cambia.passoVuoto.member": {
    one: "Step {n} ({name}) has nobody on {count} open item: the person is no longer active.",
    other: "Step {n} ({name}) has nobody on {count} open items: the person is no longer active.",
  },
  "whoApproves.approva.cambia.vaiA": "Go and fix it",
  "whoApproves.approva.cambia.pubblicaComunque": "Publish anyway",
} satisfies Translation<typeof it>;
