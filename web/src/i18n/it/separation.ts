// Separazione dei passi di approvazione (internal/engine/approval/approval.go): chi ha chiesto
// l'approvazione o ne ha deciso un passo non decide un altro passo della stessa richiesta; il sostituto
// che decide già un altro passo dello stesso iter (approval/substitutes_iteration.go).
import type { Source } from "../types";

export default {
  "separation.byAdmin":
    "Questo passo non è tuo: lo decidi d'ufficio, da amministratore. La decisione resta segnata così nella storia e nell'audit.",
  "separation.byAdmin.requested":
    "L'approvazione l'hai chiesta tu: da amministratore la puoi decidere lo stesso, d'ufficio. La decisione resta segnata così nella storia e nell'audit.",
  "separation.byAdmin.opened":
    "La richiesta l'hai aperta tu: da amministratore puoi decidere lo stesso, d'ufficio. La decisione resta segnata così nella storia e nell'audit.",
  "separation.byAdmin.contributor":
    "Risulti coinvolto nel lavoro della fase. Come amministratore puoi decidere d’ufficio. La motivazione e la decisione restano nella storia e nel registro di audit.",
  "separation.byAdmin.decided":
    "Hai già deciso un altro passo: da amministratore puoi decidere anche questo, d'ufficio. La decisione resta segnata così nella storia e nell'audit.",
  "separation.byAdmin.approve": "Approva d'ufficio",
  "separation.waits": "L'approvazione «{stage}» aspetta {who}",
  "separation.you_can": "Da amministratore la puoi decidere tu, d'ufficio.",
  "separation.decide": "Decidi d'ufficio",
  "separation.dafare": "L'hai chiesta tu: la decidi d'ufficio, con una motivazione",
  "separation.open": "Apri l'approvazione",
  "separation.transfer": "In approvazione: decide {who}",
  "separation.transfer.riga": "Trasferimento",
  "separation.transfer.importo": "Da spostare {amount}",
  "separation.notif.by_admin_approved": "{actor} ha approvato d'ufficio al posto tuo {key} ({stage}): «{reason}»",
  "separation.notif.by_admin_rejected": "{actor} ha respinto d'ufficio al posto tuo {key} ({stage}): «{reason}»",
  "separation.notif.by_admin_deferred": "{actor} ha rinviato d'ufficio al posto tuo {key} ({stage}): «{reason}»",
  "separation.byAdmin.why": "Perché decidi d'ufficio (resta nella storia)",
  "separation.byAdmin.reason": "Perché decidi d'ufficio (lo legge chi avrebbe deciso)",
  "separation.notYou.contributor":
    "Questa verifica spetta a una persona indipendente. Risulti tra gli esecutori della fase o nel gruppo che ha attestato il lavoro.",
  "separation.notYou.decided":
    "Hai già deciso un altro passo di questa approvazione: questo lo decidono gli altri del passo o il loro sostituto.",
  "separation.notYou.opened": "Hai aperto tu questa richiesta: la approva un'altra persona.",
  "separation.notYou.requested":
    "Hai chiesto tu questa approvazione: la decidono gli altri del passo o il loro sostituto.",
} satisfies Source;
