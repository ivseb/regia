// Sostituti per assenza (pages/approvals/Substitutes.tsx, docs/development/substitutes.md): sezione «Quando sei
// assente» del Profilo e della scheda della persona, casella delle approvazioni, notifiche.
import type { Source } from "../types";

export default {
  "substitutes.title": "Quando sei assente",
  "substitutes.titleOther": "Quando {name} è assente",
  "substitutes.intro":
    "Se vai in ferie o sei via per qualche giorno, scegli chi decide al posto tuo. In quel periodo le tue approvazioni arrivano anche al sostituto, che le trova nella sua casella con il tuo nome. Tu puoi sempre decidere lo stesso.",
  "substitutes.introOther":
    "Scegli chi decide al posto di {name} quando è assente. In quel periodo le sue approvazioni arrivano anche al sostituto, che le trova nella sua casella con il nome di {name}.",

  "substitutes.form.title": "Nomina un sostituto",
  "substitutes.form.who": "Chi ti sostituisce",
  "substitutes.form.whoOther": "Chi sostituisce {name}",
  "substitutes.form.from": "Dal",
  "substitutes.form.to": "Al (compreso)",
  "substitutes.form.scope": "Cosa passa al sostituto",
  "substitutes.form.note": "Nota (facoltativa)",
  "substitutes.form.notePlaceholder": "Ferie, congresso, malattia…",
  "substitutes.form.submit": "Nomina il sostituto",
  "substitutes.form.saving": "Salvataggio…",
  "substitutes.form.missing": "Scegli il sostituto e le date.",
  "substitutes.scope.approvals.label": "Solo approvazioni",
  "substitutes.scope.approvals.hint":
    "Decide al posto tuo i passi di approvazione che aspettano te: richieste, budget, timesheet e gli altri. Non presiede le sedute e non vota al posto tuo negli organi: per quelli cambia il ruolo in «Organi e sedute».",
  "substitutes.scope.short.approvals": "solo approvazioni",
  "substitutes.scope.short.all": "tutto",

  "substitutes.saved": "Fatto: {name} sostituisce dal {from} al {to}. Gli abbiamo mandato un avviso.",
  "substitutes.warning.absent_is_substitute":
    "Attenzione: in questi giorni chi si assenta sostituisce {name} (dal {from} al {to}). Le approvazioni di {name} non passano a {substitute}: se serve, nomina un altro sostituto per {name}.",
  // Separazione dei passi (engine/approval/substitutes_iteration.go).
  "substitutes.warning.shared_iter":
    "Attenzione: {substitute} e {absent} decidono passi diversi della stessa approvazione ({keys}). Da sostituto {substitute} potrà decidere un solo passo: l'altro resterà agli altri del passo o al loro sostituto.",

  "substitutes.absences.title": "Le tue assenze",
  "substitutes.absences.titleOther": "Assenze di {name}",
  "substitutes.absences.empty": "Nessun sostituto nominato.",
  "substitutes.substituting.title": "Chi sostituisci",
  "substitutes.substituting.titleOther": "Persone che {name} sostituisce",
  "substitutes.substituting.empty": "Al momento non sostituisci nessuno.",
  "substitutes.substituting.emptyOther": "Al momento {name} non sostituisce nessuno.",
  "substitutes.row.substitute": "Sostituto: {name}",
  "substitutes.row.absent": "Sostituisci {name}",
  "substitutes.row.absentOther": "Sostituisce {name}",
  "substitutes.row.period": "dal {from} al {to}",
  "substitutes.row.by": "nominato da {name}",
  "substitutes.status.future": "in arrivo",
  "substitutes.status.active": "in corso",
  "substitutes.status.past": "finita",
  "substitutes.revoke": "Revoca",
  "substitutes.revoke.active": "Chiudi adesso",
  "substitutes.revoke.future": "Cancella",
  "substitutes.revoke.label": "Revoca la sostituzione di {name} dal {from} al {to}",

  "substitutes.inbox.onBehalf": "come sostituto di {name}",
  "substitutes.decide.onBehalf": "Decidi come sostituto di {name}",

  "substitutes.notif.label": "Sostituzioni",
  "substitutes.notif.hint": "Quando qualcuno ti nomina suo sostituto o revoca la nomina.",
  "substitutes.notif.named": "<b>{member}</b> ti ha nominato sostituto dal {from} al {to}",
  "substitutes.notif.named_by": "{actor} ti ha nominato sostituto di <b>{member}</b> dal {from} al {to}",
  "substitutes.notif.revoked":
    "Non sostituisci più <b>{member}</b> dal {from} al {to}: la sostituzione è stata revocata",
} satisfies Source;
