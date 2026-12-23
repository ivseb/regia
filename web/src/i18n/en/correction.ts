// Correcting data locked by the stage: the reason dialog, the commands on the item page, history and notice.
import type { Translation } from "../types";
import type it from "../it/correction";

export default {
  "correction.title": "Correct locked data on {key}",
  "correction.stays": "It stays in “{phase}”: no new approval is needed.",
  "correction.becomes": "becomes",
  "correction.reason": "Why you are correcting it",
  "correction.told": "Will be notified: {names}.",
  "correction.toldMore": {
    one: "Will be notified: {names} and one other person.",
    other: "Will be notified: {names} and {count} other people.",
  },
  "correction.go": "Confirm the correction",
  "correction.cancel": "Cancel",
  "correction.empty": "empty",
  "correction.yes": "yes",
  "correction.no": "no",
  "correction.effect.unit": "From now on, new budgets for this request draw on “{to}”.",
  "correction.effect.noUnit": "Without a requesting unit, new budgets have no allocation to draw on.",
  "correction.effect.linked": "The budget already linked to “{names}” does not move by itself: Finance moves it.",
  "correction.effect.linkedHidden": "The budget already linked does not move by itself: Finance moves it.",
  "correction.open": "Correct",
  "correction.openField": "Correct “{name}”",
  "correction.hint": "Locked at this stage: when you save we ask you why, and the reason stays in the history.",
  "correction.askRoles": "Locked: {key} is in “{phase}”. If it is wrong, {who} can correct it without changing stage.",
  "correction.askRolesFor": {
    one: "{names}: locked in “{phase}”. If it is wrong, {who} can correct it without changing stage.",
    other: "{names}: locked in “{phase}”. If something is wrong, {who} can correct it without changing stage.",
  },
  "correction.lockedFor": {
    one: "{names}: locked in “{phase}”, can be changed up to “{until}”.",
    other: "{names}: locked in “{phase}”, can be changed up to “{until}”.",
  },
  "correction.history": "corrected “{name}”, already locked: from “{from}” to “{to}”. Reason: “{reason}”",
  "correction.historyAdmin":
    "corrected “{name}”, already locked, as an administrator: from “{from}” to “{to}”. Reason: “{reason}”",
  "correction.historyChange": "changed {name}: from “{from}” to “{to}”",
  "correction.historyReason": "Reason: “{reason}”",
  "correction.data.estimate_min": "the minimum estimate",
  "correction.data.estimate_max": "the maximum estimate",
  "correction.data.mandatory": "the regulatory requirement",
  "correction.data.regulatory_deadline": "the regulatory deadline",
  "correction.data.driver": "the main driver",
  "correction.data.unit": "the requesting unit",
  "correction.data.person_days": "the estimated days",
  "correction.data.desired_date": "the desired date",
  "correction.data.period": "the expected period",
  "correction.data.currency": "the currency",
  "correction.notif.label": "Corrections after approval",
  "correction.notif.hint": "When someone corrects locked data on something you approved or that concerns you.",
  "correction.notif.line": "{actor} corrected data already locked on {key} — {fields}: “{reason}”",
} satisfies Translation<typeof it>;
