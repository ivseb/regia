// Traduzione inglese di it/access-emergency.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/access-emergency";

export default {
  "access.part.unit_assignments": "Assignments on units and objects",
  "access.partHelp.unit_assignments":
    "Each unit manager confirms or removes the assignments in their scope; the outcome goes to compliance.",

  "access.emergency.path": "My profile",
  "access.emergency.title": "Emergency access",
  "access.emergency.intro":
    "For people who handle incidents out of hours: you give yourself access for a few hours on a unit or an object, with a reason. The manager and the administrators are told straight away and review the access afterwards.",
  "access.emergency.off": "Emergency access is not enabled in this organization: an administrator turns it on.",
  "access.emergency.noRole": "None of your roles gives emergency access.",
  "access.emergency.menu": "Emergency access",
  "access.emergency.request": "Request access",
  "access.emergency.role": "With the role",
  "access.emergency.whereLabel": "Where",
  "access.emergency.where.unit": "A unit",
  "access.emergency.where.element": "An object",
  "access.emergency.unit": "Unit",
  "access.emergency.chooseUnit": "Choose the unit",
  "access.emergency.element": "Object",
  "access.emergency.elementPlaceholder": "Key, for example APP-12",
  "access.emergency.reason": "Why you need it",
  "access.emergency.hours": "For how long",
  "access.emergency.hoursOption": { one: "{count} hour", other: "{count} hours" },
  "access.emergency.notice":
    "The access ends by itself. The unit manager and the administrators are told now and review it afterwards.",
  "access.emergency.send": "Request emergency access",
  "access.emergency.active": "Your current accesses",
  "access.emergency.until": "{role}, until {date}",
  "access.emergency.reviews": "Emergency accesses to review",
  "access.emergency.reviewsHelp":
    "The person gave themselves this access in an emergency. Close the review by saying whether it was justified and why.",
  "access.emergency.running": "Running",
  "access.emergency.period": "{role}, from {from} to {to}",
  "access.emergency.note": "Review note",
  "access.emergency.justified": "Justified",
  "access.emergency.notJustified": "Not justified",
  "access.emergency.setting.title": "Emergency access",
  "access.emergency.setting.help":
    "A person with a role marked “can request emergency access” gives themselves, in an emergency, access to a unit or an object for at most {hours} hours, with a reason. The manager and the administrators are told and review it afterwards. It gives no configuration powers.",
  "access.emergency.setting.on": "Emergency access enabled",
  "access.notif.emergency": "{member} requested emergency access to {target} for {hours} hours: it must be reviewed",
  "access.notif.emergencyEnded": "{member}'s emergency access to {target} has ended: the review is still open",

  "access.role.emergency": "Can request emergency access",
  "access.role.emergencyHelp":
    "Only for roles without administration or configuration permissions. The person who has it can give it to themselves, for a few hours, where they do not usually work.",
  "access.role.external": "Can be given to an external person",
  "access.role.expiryRequired": "Expiry required, at most {days} days",
  "access.role.until": "Until (at most {days} days from now)",
} satisfies Translation<typeof it>;
