// Signature pending on a document in review (usability review, L9): FirmaInAttesa.tsx, «Waiting on others» in To do.
import type { Translation } from "../types";
import type it from "../it/firma-attesa";

export default {
  "firma.chiesta": "Review requested by {name} {when}.",
  "firma.chiestaSenzaNome": "Review requested {when}.",
  "firma.scala": "Escalate to…",
  "firma.escalaChi":
    "If they do not reply, ask whoever administers document approvals: they can reassign the step to someone else.",
  "firma.senzaScadenza": "no deadline",
  "firma.escalaChiNome":
    "If they do not answer, ask {names}, who manage the approvals of documents: they can reassign the step to someone else.",
  "firma.scalaA": "“Escalate to…” moves {approver}'s step to a person you choose.",
  "firma.sec.titolo": "Waiting on others",
  "firma.sec.aiuto":
    "The signatures and approvals you asked for that are waiting on someone, with since when and a button to remind them. They do not count as things to do.",
  "firma.voce.fase": "stage {stage}",
  "firma.voce.chi": "from {who}",
  "firma.voce.nessuno": "nobody can decide right now",
  "firma.voce.apri": "Open",
} satisfies Translation<typeof it>;
