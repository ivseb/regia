// Impersonating a user (docs/simula-utente.md): the picker with each person's details and the bar
// that stays at the bottom while impersonating. Keys «simula.».
import type { Translation } from "../types";
import type it from "../it/simula";

export default {
  "simula.open": "View as a user",
  "simula.title": "View as a user",
  "simula.intro":
    "Choose a person to preview Regia in read-only mode or act with their permissions. The audit log records who started the session. Use the bottom bar to exit.",
  "simula.preview": "View as · read only",
  "simula.operational": "Live simulation · real changes",
  "simula.warning": "In live mode, changes take effect and the audit log also records your identity.",
  "simula.search": "Search by name, email, role or team",
  "simula.filter.label": "Show one profile only",
  "simula.filter.all": "All profiles",
  "simula.list": "People you can view as",
  "simula.empty": "No one matches the search.",
  "simula.none": "There are no other active people with access. Add them in People and access.",
  "simula.enter": "Act as {name}",
  "simula.current": "You are already viewing as them",
  "simula.current.short": "you are here now",
  "simula.summary.supplier": "Supplier {supplier}",

  "simula.card.profiles": "For Regia they are",
  "simula.card.noProfiles": "No particular profile: they see the pages common to everyone.",
  "simula.card.roles": "Roles",
  "simula.card.viaGroup": "from the group {group}",
  "simula.card.objectRoles": "Roles on items",
  "simula.card.elements": { one: "{count} item", other: "{count} items" },
  "simula.card.teams": "Teams",
  "simula.card.groups": "Groups",
  "simula.card.bodies": "Bodies",
  "simula.card.units": "Organisational units",
  "simula.card.supplier": "Supplier",
  "simula.card.lastLogin": "Last sign-in {when}",
  "simula.card.neverLogin": "Has never signed in",
  "simula.card.admin": "They administer the organisation: you would see what you already see.",

  "simula.type.standard": "member",
  "simula.type.requester": "portal requester",
  "simula.type.guest": "guest",
  "simula.type.auditor": "auditor",
  "simula.type.service": "service account",
  "simula.type.supplier": "supplier's person",

  "simula.body.chair": "chair",
  "simula.body.secretary": "secretary",
  "simula.body.member": "member",
  "simula.unit.manager": "manager",
  "simula.unit.finance_ref": "finance contact",

  "simula.bar.label": "Viewing as a user",
  "simula.bar.as": "You are viewing Regia as",
  "simula.bar.change": "Change person",
  "simula.bar.back": "Back to {name}",

  "simula.admin.enter": "Preview or act as this person",
  "simula.audit.by": "viewed as by {name}",
} satisfies Translation<typeof it>;
