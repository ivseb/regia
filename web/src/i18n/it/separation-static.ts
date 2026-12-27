// Separazione dei compiti sui ruoli (pages/admin/RoleSeparation.tsx, organization/AssignDialog.tsx) e avviso di
// quorum non raggiungibile negli organi (pages/committees/Governance.tsx).
import type { Source } from "../types";

export default {
  "separation.mode.title": "Ruoli incompatibili",
  "separation.mode.help":
    "Per ogni ruolo puoi dire con quali altri non dovrebbe stare sulla stessa persona. Qui scegli che cosa succede quando un incarico li mette insieme.",
  "separation.mode.label": "Quando un incarico mette insieme due ruoli incompatibili",
  "separation.mode.warn": "Avvisa e assegna comunque",
  "separation.mode.block": "Blocca: passa solo chi amministra, con un motivo",
  "separation.mode.saved": "Salvato.",
  "separation.opener.title": "Chi apre una richiesta e chi la approva",
  "separation.opener.help":
    "Di partenza chi apre una richiesta non può esserne lo sponsor né approvarla o approvarne il budget: serve un'altra persona. Se chi chiede e chi decide è lo stesso, per esempio in un gruppo molto piccolo, puoi permetterlo.",
  "separation.opener.allow": "Chi apre una richiesta può esserne lo sponsor e approvarne il budget",
  "separation.role.title": "Incompatibile con",
  "separation.role.help":
    "La stessa persona non dovrebbe avere questo ruolo e uno di quelli scelti sugli stessi ambiti.",
  "separation.role.none": "Non ci sono altri ruoli.",
  "separation.role.save": "Salva",
  "separation.role.saved": "Salvato.",
  "separation.warn.title": "Ruoli incompatibili",
  "separation.warn.item": "{member} ha già «{other}»: con «{role}» i due ruoli sono incompatibili.",
  "separation.warn.proceed": "L'incarico si assegna comunque e l'avviso resta nel registro.",
  "separation.blocked.cannot":
    "L'organizzazione non consente questa combinazione. Scegli un'altra persona o chiedi a chi amministra.",
  "separation.blocked.override": "Motivo dell'eccezione",
  "separation.blocked.assignAnyway": "Assegna d'ufficio",
  "separation.blocked.overrideHelp": "Chi amministra può assegnare lo stesso, d'ufficio: il motivo resta nel registro.",
  "separation.recompute.open": "Ricalcola chi firma…",
  "separation.recompute.title": "Ricalcola chi firma",
  "separation.recompute.intro":
    "Chi firma «{approver}» si è deciso all'apertura del passo. Dopo una riorganizzazione puoi ricalcolarlo: si cerca di nuovo il ruolo sull'oggetto, sull'unità responsabile e sopra di essa, poi sull'organizzazione.",
  "separation.recompute.reason": "Perché lo ricalcoli",
  "separation.recompute.reasonHelp": "Resta nel registro, con chi firmava prima e chi firma adesso.",
  "separation.recompute.confirm": "Ricalcola",
  "separation.recompute.cancel": "Annulla",
  "separation.quorum.bodyUnreachable":
    "Il quorum non è raggiungibile: {voting} votanti attivi, ne servono {required}. Cambia i membri o il quorum.",
  "separation.quorum.meetingUnreachable":
    "Il quorum non è raggiungibile: {voting} votanti attivi, ne servono {required}. La seduta non potrà deliberare.",
} satisfies Source;
