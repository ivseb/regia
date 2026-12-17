import type { Translation } from "../types";
import type it from "../it/guida-persone";

export default {
  "guidaAvvio.peopleIntro": "Start with the pilot group. You can import the rest of the organisation later. Each confirmation in the tools below changes live data.",
  "guidaAvvio.noSso": "Corporate sign-in requires server-side OIDC configuration. Test sign-in before rolling it out.",
  "guidaAvvio.noLocal": "Password sign-in is disabled on this instance. Check corporate sign-in settings.",
  "guidaAvvio.noMail": "Mail is not configured. Share local one-time invitation links through a private channel.",
  "guidaAvvio.identity": "Connect corporate identity",
  "guidaAvvio.identityHint": "Map groups, configure SCIM and preview a new colleague joining.",
  "guidaAvvio.members": "Add the first colleagues",
  "guidaAvvio.membersHint": "Invite people or create profiles. Pending invitations do not count as active staff.",
  "guidaAvvio.security": "Protect access",
  "guidaAvvio.securityHint": "Review MFA and sign-in policies before expanding the pilot.",
  "guidaAvvio.units": "Set up the organisation chart",
  "guidaAvvio.unitsHint": "Add units, managers and cost centres, or preview a CSV import.",
  "guidaAvvio.groups": "Set up access groups",
  "guidaAvvio.groupsHint": "Use groups to distribute permissions. Check PMO and demand management membership.",
  "guidaAvvio.team": "Create a team and board",
  "guidaAvvio.teamHint": "Choose a lead, add members and configure the workspace.",
  "guidaAvvio.duties": "Assign operational roles",
  "guidaAvvio.dutiesHint": "Check which activities still depend on the administrator and assign the necessary roles.",
  "guidaAvvio.off": "This module is off. Go back to Modules to enable it."
} satisfies Translation<typeof it>;
