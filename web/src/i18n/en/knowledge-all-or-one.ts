// Traduzione inglese di it/knowledge-all-or-one.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/knowledge-all-or-one";

export default {
  "knowledge.passo.firmato": {
    one: "{names} has signed: {missing} signature missing.",
    other: "{names} have signed: {missing} signatures missing.",
  },
  "knowledge.passo.nessunaFirma": {
    one: "{missing} person still has to sign: until then the document does not move on.",
    other: "{missing} people still have to sign: until then the document does not move on.",
  },
  "knowledge.passo.haiFirmato": "You have already signed: wait for the others.",
  "knowledge.passo.vaiChiApprova": "Open “Who approves”",
} satisfies Translation<typeof it>;
