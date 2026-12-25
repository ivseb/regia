import type { Source } from "../types";

export default {
  // Reparto dell'IdP, coda «da collocare», regole gruppo IdP → ruolo (Identità aziendale).
  "identity.department.claim": "Department field",
  "identity.department.claimHelp":
    "The field where corporate sign-in sends the person's department, used to place them in their primary unit. Empty: the department is not read at sign-in. With SCIM it comes from the enterprise extension (department, otherwise costCenter).",
  "identity.queue.title": "People to place",
  "identity.queue.intro":
    "The IdP sends a department that matches no unit by code, alias or name. Until you link it to a unit, these people get no rule-based assignments.",
  "identity.queue.people": {
    one: "{count} person: {names}",
    other: "{count} people: {names}",
  },
  "identity.queue.unit": "Unit",
  "identity.queue.choose": "Choose a unit",
  "identity.queue.locate": "Place",
  "identity.rules.title": "Assignment rules",
  "identity.rules.intro":
    "People in an IdP group get a role automatically. With “on their primary unit” one rule covers every department: the unit comes from each person. If the IdP removes the person from the group, the assignment from that rule is removed, and only that one.",
  "identity.rules.sentence": "People in the group “{group}” get “{role}” {scope}",
  "identity.rules.scope.primary_unit": "on their primary unit",
  "identity.rules.scope.org": "on the whole organization",
  "identity.rules.group": "IdP group",
  "identity.rules.role": "Role",
  "identity.rules.scope": "Applies to",
  "identity.rules.choose": "Choose",
  "identity.rules.preview": "See who gets it",
  "identity.rules.previewPeople": {
    one: "{count} person will get the role",
    other: "{count} people will get the role",
  },
  "identity.rules.previewUnits": {
    one: "on {count} unit",
    other: "on {count} different units",
  },
  "identity.rules.previewNames": "For example: {names}.",
  "identity.rules.previewWithout": {
    one: "{count} person has no primary unit and does not get it: {names}.",
    other: "{count} people have no primary unit and do not get it: {names}.",
  },
  "identity.rules.previewExternals": {
    one: "{count} external person never gets organization-wide roles.",
    other: "{count} external people never get organization-wide roles.",
  },
  "identity.rules.confirmOrg": "I confirm: the role applies to the whole organization",
  "identity.rules.save": "Save the rule",
  "identity.rules.delete": "Remove the rule",
  "identity.rules.deleteHelp": "The assignments it gave are removed; those given by hand stay.",
  "identity.origin.idpRule": "from an IdP rule",
  "identity.assignment.confirmBy": "to confirm by {date}",
  "identity.assignment.confirm": "Confirm",
  "identity.assignment.confirmHelp": "The person changed unit: without confirmation the assignment lapses.",
  "identity.notif.confirm": {
    one: "{member} changed unit, from “{from}” to “{to}”: one assignment awaits your confirmation by {date}",
    other: "{member} changed unit, from “{from}” to “{to}”: {count} assignments await your confirmation by {date}",
  },
  "identity.notif.lapsed":
    "The “{role}” assignment of {member} on “{unit}” has lapsed: nobody confirmed it after the move",
} satisfies Source;
