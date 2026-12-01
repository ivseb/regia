import type { Translation } from "../types";
import type it from "../it/errors-oauth";

export default {
  "errors.oauth.request_not_found": "The connection request does not exist or has expired: start again from the app.",
  "errors.oauth.disabled": "Connecting apps with OAuth is turned off on this instance.",
  "errors.oauth.tenant_unavailable": "Connecting apps is not available in this organization.",
  "errors.oauth.csrf": "The consent form is not valid: reload the page.",
  "errors.oauth.too_many_grants": "You already have 50 connected apps: disconnect some of them from your profile.",
  "errors.oauth.grant_not_found": "The connected app does not exist or is already disconnected.",
  "errors.oauth.invalid_request": "The connection request is not valid: start again from the app.",
  "errors.oauth.client_not_found": "The app does not exist or is already revoked.",
} satisfies Translation<typeof it>;
