import type { Translation } from "../types";
import type it from "../it/sostituti";

export default {
  "sostituti.title": "When you are away",
  "sostituti.titleOther": "When {name} is away",
  "sostituti.intro":
    "If you go on holiday or are away for a few days, choose who decides in your place. During that period your approvals also reach your substitute, who finds them in their inbox with your name. You can still decide yourself.",
  "sostituti.introOther":
    "Choose who decides in place of {name} while they are away. During that period their approvals also reach the substitute, who finds them in their inbox with {name}'s name.",

  "sostituti.form.title": "Name a substitute",
  "sostituti.form.who": "Who substitutes for you",
  "sostituti.form.whoOther": "Who substitutes for {name}",
  "sostituti.form.from": "From",
  "sostituti.form.to": "To (inclusive)",
  "sostituti.form.scope": "What goes to the substitute",
  "sostituti.form.note": "Note (optional)",
  "sostituti.form.notePlaceholder": "Holiday, conference, sick leave…",
  "sostituti.form.submit": "Name the substitute",
  "sostituti.form.saving": "Saving…",
  "sostituti.form.missing": "Choose the substitute and the dates.",
  "sostituti.scope.approvals.label": "Approvals only",
  "sostituti.scope.approvals.hint":
    "They decide in your place the approval steps waiting for you: requests, budget, timesheets and the others. They do not chair meetings or vote in your place on boards: for those, change the role in “Boards and meetings”.",
  "sostituti.scope.short.approvals": "approvals only",
  "sostituti.scope.short.all": "everything",

  "sostituti.saved": "Done: {name} substitutes from {from} to {to}. We sent them a notice.",
  "sostituti.warning.absent_is_substitute":
    "Note: during these days the person going away substitutes for {name} (from {from} to {to}). {name}'s approvals do not pass to {substitute}: if needed, name another substitute for {name}.",
  "sostituti.warning.shared_iter":
    "Note: {substitute} and {absent} decide different steps of the same approval ({keys}). As a substitute {substitute} will be able to decide only one step: the other will stay with the others of the step or their substitute.",

  "sostituti.absences.title": "Your absences",
  "sostituti.absences.titleOther": "{name}'s absences",
  "sostituti.absences.empty": "No substitute named.",
  "sostituti.substituting.title": "Who you substitute for",
  "sostituti.substituting.titleOther": "People {name} substitutes for",
  "sostituti.substituting.empty": "You are not substituting for anyone right now.",
  "sostituti.substituting.emptyOther": "{name} is not substituting for anyone right now.",
  "sostituti.row.substitute": "Substitute: {name}",
  "sostituti.row.absent": "You substitute for {name}",
  "sostituti.row.absentOther": "Substitutes for {name}",
  "sostituti.row.period": "from {from} to {to}",
  "sostituti.row.by": "named by {name}",
  "sostituti.status.future": "upcoming",
  "sostituti.status.active": "in progress",
  "sostituti.status.past": "ended",
  "sostituti.revoke": "Revoke",
  "sostituti.revoke.active": "End it now",
  "sostituti.revoke.future": "Delete",
  "sostituti.revoke.label": "Revoke {name}'s substitution from {from} to {to}",

  "sostituti.inbox.onBehalf": "as {name}'s substitute",
  "sostituti.decide.onBehalf": "Deciding as {name}'s substitute",

  "sostituti.notif.label": "Substitutions",
  "sostituti.notif.hint": "When someone names you as their substitute or revokes it.",
  "sostituti.notif.named": "<b>{member}</b> named you as their substitute from {from} to {to}",
  "sostituti.notif.named_by": "{actor} named you as <b>{member}</b>'s substitute from {from} to {to}",
  "sostituti.notif.revoked":
    "You no longer substitute for <b>{member}</b> from {from} to {to}: the substitution was revoked",
} satisfies Translation<typeof it>;
