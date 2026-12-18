// Traduzione inglese di it/substitutes.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/substitutes";

export default {
  "substitutes.title": "When you are away",
  "substitutes.titleOther": "When {name} is away",
  "substitutes.intro":
    "If you go on holiday or are away for a few days, choose who decides in your place. During that period your approvals also reach your substitute, who finds them in their inbox with your name. You can still decide yourself.",
  "substitutes.introOther":
    "Choose who decides in place of {name} while they are away. During that period their approvals also reach the substitute, who finds them in their inbox with {name}'s name.",

  "substitutes.form.title": "Name a substitute",
  "substitutes.form.who": "Who substitutes for you",
  "substitutes.form.whoOther": "Who substitutes for {name}",
  "substitutes.form.from": "From",
  "substitutes.form.to": "To (inclusive)",
  "substitutes.form.scope": "What goes to the substitute",
  "substitutes.form.note": "Note (optional)",
  "substitutes.form.notePlaceholder": "Holiday, conference, sick leave…",
  "substitutes.form.submit": "Name the substitute",
  "substitutes.form.saving": "Saving…",
  "substitutes.form.missing": "Choose the substitute and the dates.",
  "substitutes.scope.approvals.label": "Approvals only",
  "substitutes.scope.approvals.hint":
    "They decide in your place the approval steps waiting for you: requests, budget, timesheets and the others. They do not chair meetings or vote in your place on boards: for those, change the role in “Boards and meetings”.",
  "substitutes.scope.short.approvals": "approvals only",
  "substitutes.scope.short.all": "everything",

  "substitutes.saved": "Done: {name} substitutes from {from} to {to}. We sent them a notice.",
  "substitutes.warning.absent_is_substitute":
    "Note: during these days the person going away substitutes for {name} (from {from} to {to}). {name}'s approvals do not pass to {substitute}: if needed, name another substitute for {name}.",
  "substitutes.warning.shared_iter":
    "Note: {substitute} and {absent} decide different steps of the same approval ({keys}). As a substitute {substitute} will be able to decide only one step: the other will stay with the others of the step or their substitute.",

  "substitutes.absences.title": "Your absences",
  "substitutes.absences.titleOther": "{name}'s absences",
  "substitutes.absences.empty": "No substitute named.",
  "substitutes.substituting.title": "Who you substitute for",
  "substitutes.substituting.titleOther": "People {name} substitutes for",
  "substitutes.substituting.empty": "You are not substituting for anyone right now.",
  "substitutes.substituting.emptyOther": "{name} is not substituting for anyone right now.",
  "substitutes.row.substitute": "Substitute: {name}",
  "substitutes.row.absent": "You substitute for {name}",
  "substitutes.row.absentOther": "Substitutes for {name}",
  "substitutes.row.period": "from {from} to {to}",
  "substitutes.row.by": "named by {name}",
  "substitutes.status.future": "upcoming",
  "substitutes.status.active": "in progress",
  "substitutes.status.past": "ended",
  "substitutes.revoke": "Revoke",
  "substitutes.revoke.active": "End it now",
  "substitutes.revoke.future": "Delete",
  "substitutes.revoke.label": "Revoke {name}'s substitution from {from} to {to}",

  "substitutes.inbox.onBehalf": "as {name}'s substitute",
  "substitutes.decide.onBehalf": "Deciding as {name}'s substitute",

  "substitutes.notif.label": "Substitutions",
  "substitutes.notif.hint": "When someone names you as their substitute or revokes it.",
  "substitutes.notif.named": "<b>{member}</b> named you as their substitute from {from} to {to}",
  "substitutes.notif.named_by": "{actor} named you as <b>{member}</b>'s substitute from {from} to {to}",
  "substitutes.notif.revoked":
    "You no longer substitute for <b>{member}</b> from {from} to {to}: the substitution was revoked",
} satisfies Translation<typeof it>;
