// “Who approves”: “everyone must sign” / “one is enough” (K1), groups and steps nobody can do (K9). Usability review, 10 Dec 2026.
import type { Translation } from "../types";
import type it from "../it/chi-approva-tuttiuno";

export default {
  "chi.approva.modo.titolo": "Who must sign",
  "chi.approva.modo.tutti": "Everyone must sign",
  "chi.approva.modo.uno": "One is enough",
  "chi.approva.modo.fraTutti": "Everyone must sign: {names}",
  "chi.approva.modo.fraTuttiRuolo": "Everyone with this role must sign",
  "chi.approva.modo.fraUnoRuolo": "One person with this role is enough",
  "chi.approva.modo.fraUno": "One is enough from: {names}",
  "chi.approva.gruppo.gruppi": "Groups",
  "chi.approva.cambia.modoTutti": "Step {n} ({names}): now everyone must sign.",
  "chi.approva.cambia.modoUno": "Step {n} ({names}): now one is enough.",
  "chi.approva.cambia.passoVuoto.group": {
    one: "Step {n} ({name}) has nobody on {count} open item: add people to the group or pick another approver.",
    other: "Step {n} ({name}) has nobody on {count} open items: add people to the group or pick another approver.",
  },
  "chi.approva.cambia.passoVuoto.body": {
    one: "Step {n} ({name}) has nobody on {count} open item: the body has no voting members.",
    other: "Step {n} ({name}) has nobody on {count} open items: the body has no voting members.",
  },
  "chi.approva.cambia.passoVuoto.member": {
    one: "Step {n} ({name}) has nobody on {count} open item: the person is no longer active.",
    other: "Step {n} ({name}) has nobody on {count} open items: the person is no longer active.",
  },
  "chi.approva.cambia.vaiA": "Go and fix it",
  "chi.approva.cambia.pubblicaComunque": "Publish anyway",
} satisfies Translation<typeof it>;
