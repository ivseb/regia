// Sostituti per assenza (pages/Sostituti.tsx, docs/sviluppo/sostituti.md): sezione «Quando sei
// assente» del Profilo e della scheda della persona, casella delle approvazioni, notifiche.
import type { Source } from "../types";

export default {
  "sostituti.title": "Quando sei assente",
  "sostituti.titleOther": "Quando {name} è assente",
  "sostituti.intro": "Se vai in ferie o sei via per qualche giorno, scegli chi decide al posto tuo. In quel periodo le tue approvazioni arrivano anche al sostituto, che le trova nella sua casella con il tuo nome. Tu puoi sempre decidere lo stesso.",
  "sostituti.introOther": "Scegli chi decide al posto di {name} quando è assente. In quel periodo le sue approvazioni arrivano anche al sostituto, che le trova nella sua casella con il nome di {name}.",

  "sostituti.form.title": "Nomina un sostituto",
  "sostituti.form.who": "Chi ti sostituisce",
  "sostituti.form.whoOther": "Chi sostituisce {name}",
  "sostituti.form.from": "Dal",
  "sostituti.form.to": "Al (compreso)",
  "sostituti.form.scope": "Cosa passa al sostituto",
  "sostituti.form.note": "Nota (facoltativa)",
  "sostituti.form.notePlaceholder": "Ferie, congresso, malattia…",
  "sostituti.form.submit": "Nomina il sostituto",
  "sostituti.form.saving": "Salvataggio…",
  "sostituti.form.missing": "Scegli il sostituto e le date.",
  "sostituti.scope.approvals.label": "Solo approvazioni",
  "sostituti.scope.approvals.hint": "Decide al posto tuo i passi di approvazione che aspettano te: richieste, budget, timesheet e gli altri.",
  "sostituti.scope.all.label": "Tutto",
  "sostituti.scope.all.hint": "Le approvazioni e, quando Regia li aggiungerà, gli altri compiti che si possono affidare a un sostituto. Oggi vale come «solo approvazioni».",
  "sostituti.scope.short.approvals": "solo approvazioni",
  "sostituti.scope.short.all": "tutto",

  "sostituti.saved": "Fatto: {name} sostituisce dal {from} al {to}. Gli abbiamo mandato un avviso.",
  "sostituti.warning.absent_is_substitute": "Attenzione: in questi giorni chi si assenta sostituisce {name} (dal {from} al {to}). Le approvazioni di {name} non passano a {substitute}: se serve, nomina un altro sostituto per {name}.",
  // Separazione dei passi (engine/approval/sostituti_iter.go).
  "sostituti.warning.shared_iter": "Attenzione: {substitute} e {absent} decidono passi diversi della stessa approvazione ({keys}). Da sostituto {substitute} potrà decidere un solo passo: l'altro resterà agli altri del passo o al loro sostituto.",

  "sostituti.absences.title": "Le tue assenze",
  "sostituti.absences.titleOther": "Assenze di {name}",
  "sostituti.absences.empty": "Nessun sostituto nominato.",
  "sostituti.substituting.title": "Chi sostituisci",
  "sostituti.substituting.titleOther": "Chi sostituisce {name}",
  "sostituti.substituting.empty": "Al momento non sostituisci nessuno.",
  "sostituti.substituting.emptyOther": "Al momento {name} non sostituisce nessuno.",
  "sostituti.row.substitute": "Sostituto: {name}",
  "sostituti.row.absent": "Sostituisci {name}",
  "sostituti.row.absentOther": "Sostituisce {name}",
  "sostituti.row.period": "dal {from} al {to}",
  "sostituti.row.by": "nominato da {name}",
  "sostituti.status.future": "in arrivo",
  "sostituti.status.active": "in corso",
  "sostituti.status.past": "finita",
  "sostituti.revoke": "Revoca",
  "sostituti.revoke.active": "Chiudi adesso",
  "sostituti.revoke.future": "Cancella",
  "sostituti.revoke.label": "Revoca la sostituzione di {name} dal {from} al {to}",

  "sostituti.inbox.onBehalf": "come sostituto di {name}",
  "sostituti.decide.onBehalf": "Decidi come sostituto di {name}",

  "sostituti.notif.label": "Sostituzioni",
  "sostituti.notif.hint": "Quando qualcuno ti nomina suo sostituto o revoca la nomina.",
  "sostituti.notif.named": "<b>{member}</b> ti ha nominato sostituto dal {from} al {to}",
  "sostituti.notif.named_by": "{actor} ti ha nominato sostituto di <b>{member}</b> dal {from} al {to}",
  "sostituti.notif.revoked": "Non sostituisci più <b>{member}</b> dal {from} al {to}: la sostituzione è stata revocata",
} satisfies Source;
