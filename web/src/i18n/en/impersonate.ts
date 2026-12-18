// Traduzione inglese di it/impersonate.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/impersonate";

export default {
  "impersonate.open": "View as a user",
  "impersonate.title": "View as a user",
  "impersonate.intro":
    "Choose a person to preview Regia in read-only mode or act with their permissions. The audit log records who started the session. Use the bottom bar to exit.",
  "impersonate.preview": "View as · read only",
  "impersonate.operational": "Live simulation · real changes",
  "impersonate.warning": "In live mode, changes take effect and the audit log also records your identity.",
  "impersonate.search": "Search by name, email, role or team",
  "impersonate.filter.label": "Show one profile only",
  "impersonate.filter.all": "All profiles",
  "impersonate.list": "People you can view as",
  "impersonate.empty": "No one matches the search.",
  "impersonate.none": "There are no other active people with access. Add them in People and access.",
  "impersonate.enter": "Act as {name}",
  "impersonate.current": "You are already viewing as them",
  "impersonate.current.short": "you are here now",
  "impersonate.summary.supplier": "Supplier {supplier}",

  "impersonate.card.profiles": "For Regia they are",
  "impersonate.card.noProfiles": "No particular profile: they see the pages common to everyone.",
  "impersonate.card.roles": "Roles",
  "impersonate.card.viaGroup": "from the group {group}",
  "impersonate.card.objectRoles": "Roles on items",
  "impersonate.card.elements": { one: "{count} item", other: "{count} items" },
  "impersonate.card.teams": "Teams",
  "impersonate.card.groups": "Groups",
  "impersonate.card.bodies": "Bodies",
  "impersonate.card.units": "Organisational units",
  "impersonate.card.supplier": "Supplier",
  "impersonate.card.lastLogin": "Last sign-in {when}",
  "impersonate.card.neverLogin": "Has never signed in",
  "impersonate.card.admin": "They administer the organisation: you would see what you already see.",

  "impersonate.type.standard": "member",
  "impersonate.type.requester": "portal requester",
  "impersonate.type.guest": "guest",
  "impersonate.type.auditor": "auditor",
  "impersonate.type.service": "service account",
  "impersonate.type.supplier": "supplier's person",

  "impersonate.body.chair": "chair",
  "impersonate.body.secretary": "secretary",
  "impersonate.body.member": "member",
  "impersonate.unit.manager": "manager",
  "impersonate.unit.finance_ref": "finance contact",

  "impersonate.bar.label": "Viewing as a user",
  "impersonate.bar.as": "You are viewing Regia as",
  "impersonate.bar.change": "Change person",
  "impersonate.bar.back": "Back to {name}",

  "impersonate.admin.enter": "Preview or act as this person",
  "impersonate.audit.by": "viewed as by {name}",
} satisfies Translation<typeof it>;
