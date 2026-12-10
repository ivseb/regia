// A document's approval step: who has signed and how many signatures are missing (K1, 10 Dec 2026).
import type { Translation } from "../types";
import type it from "../it/knowledge-tuttiuno";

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
