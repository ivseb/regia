// Traduzione inglese di it/whoApproves-automatic.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/whoApproves-automatic";

export default {
  "whoApproves.approva.automatic.legend": "What opens the gate",
  "whoApproves.approva.automatic.sign": "The signature of the people you choose below",
  "whoApproves.approva.automatic.none":
    "No signature: the gate opens by itself once the documents required up to that phase are approved",
  "whoApproves.approva.automatic.noDocuments": "A phase with no required documents opens once its work is done.",
  "whoApproves.approva.automatic.short": "No signature: it opens by itself",
  "whoApproves.approva.cambia.signatureDropped":
    "“{soglia}”: no signature is needed any more (before {prima}). The gate opens by itself once the required documents are approved. In running projects, the gates that are already ready open shortly after.",
  "whoApproves.approva.cambia.signatureRequired":
    "“{soglia}”: the gate no longer opens by itself, it needs a signature: {dopo}. The gates already open stay open.",
} satisfies Translation<typeof it>;
