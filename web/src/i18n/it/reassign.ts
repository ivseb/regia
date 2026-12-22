// Riassegnare un passo di approvazione fermo, dalla scheda Approvazioni della richiesta (pages/approvals/ReassignStep.tsx).
import type { Source } from "../types";

export default {
  "reassign.open": "Riassegna…",
  "reassign.title": "Riassegna il passo",
  "reassign.intro":
    "Il passo di «{approver}» è fermo? Affidalo a una persona precisa: deciderà al posto di chi lo aveva.",
  "reassign.who": "A chi lo affidi?",
  "reassign.reason": "Perché lo riassegni?",
  "reassign.reasonHelp": "Obbligatorio: resta nella storia della richiesta e nel registro delle attività.",
  "reassign.p.inbox":
    "Il passo esce da «Da fare» di chi lo aveva ed entra in quello della persona scelta; se tocca a lei adesso, riceve subito un avviso.",
  "reassign.p.history": "Nella storia della richiesta restano da chi a chi, chi l'ha riassegnato e perché.",
  "reassign.p.decisions": "Le decisioni già prese e gli altri passi non cambiano.",
  "reassign.confirm": "Riassegna",
  "reassign.cancel": "Annulla",
  "reassign.note": "Riassegnato da {from} a {to} il {date} ({by}): «{reason}»",
  "reassign.climbed.unit":
    "Salito da «{unit}»: lì nessuno con il ruolo poteva firmare, perché ha preparato l'oggetto, ha chiesto l'approvazione o ne ha deciso un altro passo, da sé o tramite il sostituto.",
  "reassign.climbed.element":
    "Salito dall'oggetto: chi ha il ruolo sull'oggetto non poteva firmare, perché l'ha preparato, ha chiesto l'approvazione o ne ha deciso un altro passo, da sé o tramite il sostituto.",
} satisfies Source;
