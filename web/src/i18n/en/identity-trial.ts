// Accesso aziendale: la prova dei gruppi e come si separano.
import type { Source } from "../types";

export default {
  "identity.trial.title": "Try corporate sign-in",
  "identity.trial.start": "Try it",
  "identity.trial.again": "Try again",
  "identity.trial.help":
    "You sign in with your corporate account and Regia shows which groups it recognises with the saved settings. Nothing changes: neither your session nor your groups.",
  "identity.trial.who": "Tried with {account}, {when}",
  "identity.trial.recognised": {
    one: "Regia recognised {count} group: {names}.",
    other: "Regia recognised {count} groups: {names}.",
  },
  "identity.trial.status.read": "The field “{claim}” is there but empty: this account is not in any group.",
  "identity.trial.status.absent": "The field “{claim}” is not in what corporate sign-in sends.",
  "identity.trial.status.unreadable": "The field “{claim}” is there, but Regia cannot read it as a list of groups.",
  "identity.trial.others": "The groups could be in one of these fields:",
  "identity.trial.othersGood": "Other fields with a list:",
  "identity.trial.use": "Use this",
  "identity.trial.useNamed": "Use the field {claim}",
  "identity.trial.toSave": "chosen: now press Save",
  "identity.trial.problem.denied": "The trial sign-in was cancelled or refused by corporate sign-in.",
  "identity.trial.problem.unavailable": "Corporate sign-in is not responding: try again in a few minutes.",
  "identity.trial.problem.invalid":
    "Corporate sign-in answered, but the answer is not valid: check the single sign-on configuration.",
  "identity.trial.separator": "How groups are separated",
  "identity.trial.separator.list": "They come as a list",
  "identity.trial.separator.comma": "In one text, with a comma",
  "identity.trial.separator.semicolon": "In one text, with a semicolon",
  "identity.trial.separator.pipe": "In one text, with a vertical bar",
  "identity.trial.separator.space": "In one text, with a space",
  "identity.trial.separatorHelp":
    "They almost always come as a list. Change this only if corporate sign-in sends the groups as a single text.",
  "identity.trial.unreadableSince":
    "Since {date} the groups from corporate sign-in have been arriving in a form Regia cannot read. Nobody lost their groups, but changes no longer arrive: try it below and fix the groups field.",
  "identity.trial.notif":
    "The groups from corporate sign-in can no longer be read: nobody lost theirs, but they are no longer updated",
} satisfies Source;
