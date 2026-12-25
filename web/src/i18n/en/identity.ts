// Traduzione inglese di it/identity.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/identity";

export default {
  "identity.sim.title": "Simulate a group change",
  "identity.sim.intro":
    "Select an active person. Pick the group to leave, the group to join, or both for a transfer. You can model a hypothetical mapping to a local group. The company directory is never contacted.",
  "identity.sim.filter": "Search by name or email",
  "identity.sim.member": "Person to check",
  "identity.sim.choose": "Choose a person",
  "identity.sim.skip": "No change",
  "identity.sim.from": "Leave",
  "identity.sim.to": "Join",
  "identity.sim.hypothesis": "Hypothetical",
  "identity.sim.check": "Simulate change",
  "identity.sim.unchanged": "Preview complete. No changes were saved.",
  "identity.sim.noAdmin": "This change cannot be applied. No active administrator would remain.",
  "identity.sim.added": "Permissions gained",
  "identity.sim.lost": "Permissions lost",
  "identity.sim.addedSources": "New roles and source groups",
  "identity.sim.lostSources": "Removed roles and source groups",
  "identity.sim.remaining": "Remaining roles including local assignments",
  "identity.sim.beforeRoles": "Item assignments before the change",
  "identity.sim.afterRoles": "Item assignments after the change",
  "identity.intro":
    "The company IdP (Entra ID, Okta, Kanidm) governs who gets in and which groups they belong to. People who come in this way get no roles, only those of the mapped groups, and see only what they have a role on.",
  "identity.oidcOff":
    "OIDC single sign-on is not configured on this instance: creation at first sign-in and the groups field have no effect until the REGIA_OIDC_* variables are set. SCIM works anyway.",
  "identity.allMembersWarning":
    "Warning: the “All members” group has these roles: {roles}. Everyone who comes in from the IdP gets them too, external people included.",
  "identity.onlyViewer": {
    one: "{count} person has “Reader” assigned directly as their only role, the old default for invitations: check whether they really need it.",
    other:
      "{count} people have “Reader” assigned directly as their only role, the old default for invitations: check whether they really need it.",
  },
  "identity.onlyViewerLink": "Go to members",
  "identity.firstLogin": "First sign-in",
  "identity.provisioning": "Create the member at first sign-in with the IdP",
  "identity.provisioningHelp":
    "It needs an email verified by the IdP with an allowed domain, or at least one IdP group mapped here. The member starts with no roles.",
  "identity.domains": "Allowed email domains",
  "identity.domainsPlaceholder": "example.com",
  "identity.domainsHelp": "One per line. People with another domain get in only if they are in a mapped group.",
  "identity.claim": "Groups field",
  "identity.claimHelp":
    "The field where corporate sign-in sends the groups, usually groups. If it is inside another one, write the path, for example realm_access.roles; for a list of objects add the field with the name, groups[].name. If it only comes with a dedicated scope, add it to REGIA_OIDC_SCOPES.",
  "identity.saved": "Settings saved.",
  "identity.groups": "Corporate groups",
  "identity.groupsHelp":
    "The groups that arrive from corporate sign-in. One counts only when a Regia group uses it: choose it in the group's page, under People → Groups.",
  "identity.sourceScim": "Source of groups: SCIM (there is an active token). The groups field at sign-in is not used.",
  "identity.sourceClaim":
    "Source of groups: the “{claim}” field at every sign-in. If it is missing or cannot be read, groups are left as they are.",
  "identity.source.scim": "SCIM",
  "identity.source.oidc": "seen at sign-in",
  "identity.source.manual": "added by hand",
  "identity.people": { one: "{count} person", other: "{count} people" },
  "identity.unmapped": "No Regia group uses it.",
  "identity.forget": "Forget",
  "identity.forgetConfirm": "Confirm: linked groups go back to manual",
  "identity.noGroups":
    "No groups yet: they appear at the first sign-in or the first SCIM sync, or you can add them here.",
  "identity.externalId": "Identifier in the IdP (name or object ID)",
  "identity.displayName": "Display name",
  "identity.addGroup": "Add group",
  "identity.scim": "SCIM provisioning",
  "identity.scimHelp":
    "With SCIM the IdP creates people, suspends them when they leave and keeps groups up to date, without waiting for them to sign in. Deactivation in the IdP suspends the member and closes sessions and tokens at once.",
  "identity.scimURL": "Base URL to give the IdP",
  "identity.tokens": "SCIM tokens",
  "identity.tokenOnce": "SCIM token: copy it now, it won't be shown again",
  "identity.tokenOnceNote": "Paste it into the IdP as the secret token (Bearer).",
  "identity.lastUsed": "used {when}",
  "identity.neverUsed": "never used",
  "identity.revoke": "Revoke",
  "identity.revokeConfirm": "Confirm revocation",
  "identity.noTokens": "No tokens: SCIM is off.",
  "identity.tokenName": "Token name (for example Entra ID)",
  "identity.newToken": "Create token",
  "identity.badge.oidc": "from IdP",
  "identity.badge.scim": "from the corporate directory",
  "identity.badge.suspendedIdp": "suspended by IdP",
  "identity.badge.onlyViewer": "Reader only",
  "identity.confirmToMember": "Confirm: the “Requester” role is removed",
} satisfies Translation<typeof it>;
