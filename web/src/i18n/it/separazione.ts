// Separazione dei passi di approvazione (internal/engine/approval/approval.go): chi ha chiesto
// l'approvazione o ne ha deciso un passo non decide un altro passo della stessa richiesta; il sostituto
// che decide già un altro passo dello stesso iter (approval/substitutes_iteration.go).
import type { Source } from "../types";

export default {
  "separazione.byAdmin":
    "Questo passo non è tuo: lo decidi d'ufficio, da amministratore. La decisione resta segnata così nella storia e nell'audit.",
  "separazione.byAdmin.requested":
    "L'approvazione l'hai chiesta tu: da amministratore la puoi decidere lo stesso, d'ufficio. La decisione resta segnata così nella storia e nell'audit.",
  "separazione.byAdmin.contributor":
    "Risulti coinvolto nel lavoro della fase. Come amministratore puoi decidere d’ufficio. La motivazione e la decisione restano nella storia e nel registro di audit.",
  "separazione.byAdmin.decided":
    "Hai già deciso un altro passo: da amministratore puoi decidere anche questo, d'ufficio. La decisione resta segnata così nella storia e nell'audit.",
  "separazione.byAdmin.approve": "Approva d'ufficio",
  "separazione.aspetta": "L'approvazione «{stage}» aspetta {who}",
  "separazione.puoi": "Da amministratore la puoi decidere tu, d'ufficio.",
  "separazione.decidi": "Decidi d'ufficio",
  "separazione.dafare": "L'hai chiesta tu: la decidi d'ufficio, con una motivazione",
  "separazione.apri": "Apri l'approvazione",
  "separazione.trasferimento": "In approvazione: decide {who}",
  "separazione.trasferimento.riga": "Trasferimento",
  "separazione.trasferimento.importo": "Da spostare {amount}",
  "separazione.notif.by_admin_approved": "{actor} ha approvato d'ufficio al posto tuo {key} ({stage}): «{reason}»",
  "separazione.notif.by_admin_rejected": "{actor} ha respinto d'ufficio al posto tuo {key} ({stage}): «{reason}»",
  "separazione.notif.by_admin_deferred": "{actor} ha rinviato d'ufficio al posto tuo {key} ({stage}): «{reason}»",
  "separazione.byAdmin.why": "Perché decidi d'ufficio (resta nella storia)",
  "separazione.byAdmin.reason": "Perché decidi d'ufficio (lo legge chi avrebbe deciso)",
  "separazione.notYou.contributor":
    "Questa verifica spetta a una persona indipendente. Risulti tra gli esecutori della fase o nel gruppo che ha attestato il lavoro.",
  "separazione.notYou.decided":
    "Hai già deciso un altro passo di questa approvazione: questo lo decidono gli altri del passo o il loro sostituto.",
  "separazione.notYou.requested":
    "Hai chiesto tu questa approvazione: la decidono gli altri del passo o il loro sostituto.",
} satisfies Source;
