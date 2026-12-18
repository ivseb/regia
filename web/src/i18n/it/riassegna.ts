// Riassegnare un passo di approvazione fermo, dalla scheda Approvazioni della richiesta (pages/RiassegnaPasso.tsx).
import type { Source } from "../types";

export default {
  "riassegna.open": "Riassegna…",
  "riassegna.title": "Riassegna il passo",
  "riassegna.intro":
    "Il passo di «{approver}» è fermo? Affidalo a una persona precisa: deciderà al posto di chi lo aveva.",
  "riassegna.who": "A chi lo affidi?",
  "riassegna.reason": "Perché lo riassegni?",
  "riassegna.reasonHelp": "Obbligatorio: resta nella storia della richiesta e nel registro delle attività.",
  "riassegna.p.inbox":
    "Il passo esce da «Da fare» di chi lo aveva ed entra in quello della persona scelta; se tocca a lei adesso, riceve subito un avviso.",
  "riassegna.p.history": "Nella storia della richiesta restano da chi a chi, chi l'ha riassegnato e perché.",
  "riassegna.p.decisions": "Le decisioni già prese e gli altri passi non cambiano.",
  "riassegna.confirm": "Riassegna",
  "riassegna.cancel": "Annulla",
  "riassegna.note": "Riassegnato da {from} a {to} il {date} ({by}): «{reason}»",
} satisfies Source;
