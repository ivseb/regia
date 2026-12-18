// Traduzione inglese di it/oauth.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/oauth";

export default {
  "oauth.consent.title": "Connect “{name}” to Regia?",
  "oauth.consent.loadingTitle": "Connecting an app",
  "oauth.consent.errorTitle": "The connection is not possible",
  "oauth.consent.goingTitle": "“{name}” connected",
  "oauth.consent.going": "Going back to the app: you can close this page once the app confirms the connection.",
  "oauth.consent.deniedTitle": "Connection denied",
  "oauth.consent.denied": "Going back to the app with the denial: it has no access to Regia.",
  "oauth.consent.intro":
    "An app asks to work on Regia with your account ({email}) through the MCP server: it searches and reads only what you can see and, if you allow it, prepares proposed changes that you confirm.",
  "oauth.consent.app": "App",
  "oauth.consent.appUnverified":
    "This is the name the app gives itself: Regia does not verify it. Continue only if you have just started the connection yourself.",
  "oauth.consent.returnTo": "After consent you go back to",
  "oauth.consent.loopback": "this computer (an app installed here)",
  "oauth.consent.remote": "a service on the Internet: check that it belongs to the app you are connecting",
  "oauth.consent.registered": "App registered on",
  "oauth.consent.organization": "Organization",
  "oauth.consent.noOrg":
    "Apps cannot be connected in any of your organizations: an administrator must turn on the MCP server and the OAuth connection.",
  "oauth.consent.reason.suspended": "organization suspended",
  "oauth.consent.reason.mcpOff": "the MCP server is off",
  "oauth.consent.reason.oauthOff": "the OAuth connection is off",
  "oauth.consent.permissions": "What it can do",
  "oauth.consent.readOnly": "Read only",
  "oauth.consent.readOnlyHelp": "Searches and reads the items you can see. It does not prepare changes.",
  "oauth.consent.write": "Read and propose changes",
  "oauth.consent.writeHelp":
    "Also creates, updates, links, comments and logs time as proposals that apply only after your yes, and proposes test cases, stories and impacts to decide in the interface. Always with your permissions.",
  "oauth.consent.writeNotRequested": "The app asked only to read.",
  "oauth.consent.writeNoPermission": "In this organization you only have read permissions.",
  "oauth.consent.note":
    "The connection lasts at most one year and follows your current permissions. Disconnect it whenever you like from your profile, in “Connected apps”.",
  "oauth.consent.allow": "Allow",
  "oauth.consent.deny": "Deny",
  "oauth.consent.backHome": "Go to Regia",
  "oauth.consent.error.client":
    "The app asking for the connection is not registered or has been revoked. Start again from the app.",
  "oauth.consent.error.redirect":
    "The address the app asks to return to is not one it registered: for safety the connection stops here.",
  "oauth.consent.error.off":
    "Connecting apps with OAuth is turned off on this Regia instance. You can use a personal API token.",
  "oauth.consent.error.tooMany": "Too many connection requests from this address: try again in a few minutes.",
  "oauth.consent.error.missing": "The connection request is missing: start again from the app.",
  "oauth.consent.error.request":
    "The app's connection request is not valid and Regia does not send it back to the app. Start again from the app; if it happens again, tell its developers.",
  "oauth.consent.motivo.pkce": "Reason: PKCE protection with the S256 method is missing, and Regia always requires it.",
  "oauth.consent.motivo.scope":
    "Reason: the app asks for permissions Regia does not know (allowed: mcp:read and mcp:write).",
  "oauth.consent.motivo.target": "Reason: the app asks for access to a resource other than this instance's MCP server.",
  "oauth.consent.motivo.responseType": "Reason: the app asks for a response type other than the authorization code.",
  "oauth.consent.motivo.other": "Reason: a parameter of the request is not valid.",

  "oauth.apps.title": "Connected apps",
  "oauth.apps.text":
    "The apps you connected to the MCP server in {org} by giving consent: Claude, Claude Code, VS Code, Cursor… They work with your permissions, with no token to copy. Disconnect them when you no longer need them.",
  "oauth.apps.unavailable":
    "In this organization the OAuth connection is not available right now: connected apps do not work until an administrator turns it back on.",
  "oauth.apps.empty":
    "No connected apps. To connect one, give the app this address: the first time it opens Regia for sign-in and consent.",
  "oauth.apps.emptyOff": "No connected apps.",
  "oauth.apps.readOnly": "read only",
  "oauth.apps.write": "read and propose",
  "oauth.apps.returnTo": "returns to {host}",
  "oauth.apps.clientRevoked": "App revoked on this instance: it no longer works",
  "oauth.apps.connected": "connected on {date}",
  "oauth.apps.lastUsed": "used {when}",
  "oauth.apps.neverUsed": "never used",
  "oauth.apps.revoke": "Disconnect",
  "oauth.apps.revokeLabel": "Disconnect {name}",
  "oauth.apps.confirmRevoke": "Confirm: disconnect",

  "oauth.tenant.title": "OAuth connection",
  "oauth.tenant.intro":
    "People connect Claude, Claude Code, VS Code or Cursor by giving the app only the MCP server address: the app opens Regia, the person signs in (single sign-on too) and gives consent. No token to copy; personal tokens remain.",
  "oauth.tenant.enable": "OAuth connection on",
  "oauth.tenant.enableHelp":
    "When off, connected apps stop working at once and the consent page does not offer this organization.",
  "oauth.tenant.mcpOff": "It works only when the MCP server is turned on.",
  "oauth.tenant.instanceOff": "The super administrator turned off OAuth for the MCP server on the whole instance.",
  "oauth.tenant.registrationOff":
    "Registering new apps is turned off on this instance: only apps already registered can connect.",
  "oauth.tenant.grants": { one: "{count} connected app", other: "{count} connected apps" },
  "oauth.tenant.noGrants": "No connected apps in this organization.",

  "oauth.platform.title": "OAuth for the MCP server",
  "oauth.platform.intro":
    "Regia itself authorizes the apps that connect to the MCP server: apps register themselves, people give consent in their organization. Here you turn everything off, or only the registration of new apps, and revoke an app in all organizations.",
  "oauth.platform.issuer": "Authorization server address:",
  "oauth.platform.noBaseURL":
    "REGIA_BASE_URL is not set: the address is taken from each request. Set it in production, so that apps and tokens do not depend on the Host header.",
  "oauth.platform.enable": "OAuth for the MCP server on",
  "oauth.platform.enableHelp":
    "When off, there is no metadata and no consent, and issued tokens stop working. Personal tokens remain.",
  "oauth.platform.registration": "App registration on",
  "oauth.platform.registrationHelp":
    "Apps register themselves (dynamic registration), at most {max}; one registered and never used is deleted after a day. When off, only apps already registered can connect.",
  "oauth.platform.clients": { one: "{count} registered app", other: "{count} registered apps" },
  "oauth.platform.noClients": "No registered apps.",
  "oauth.platform.registered": "registered on {date}",
  "oauth.platform.grants": { one: "{count} active connection", other: "{count} active connections" },
  "oauth.platform.revoked": "revoked on {date}",
  "oauth.platform.revoke": "Revoke",
  "oauth.platform.revokeLabel": "Revoke {name}",
  "oauth.platform.confirmRevoke": "Confirm: revoke in all organizations",
} satisfies Translation<typeof it>;
