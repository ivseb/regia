// Il passo di approvazione di un documento: chi ha firmato e quante firme mancano (K1, 10/12/2026).
import type { Source } from "../types";

export default {
  "knowledge.passo.firmato": {
    one: "Ha firmato {names}: manca {missing} firma.",
    other: "Hanno firmato {names}: mancano {missing} firme.",
  },
  "knowledge.passo.nessunaFirma": {
    one: "Deve firmare {missing} persona: finché non firma il documento non passa oltre.",
    other: "Devono firmare {missing} persone: finché non firmano il documento non passa oltre.",
  },
  "knowledge.passo.haiFirmato": "Hai già firmato: aspetta le firme degli altri.",
  "knowledge.passo.vaiChiApprova": "Apri «Chi approva»",
} satisfies Source;
