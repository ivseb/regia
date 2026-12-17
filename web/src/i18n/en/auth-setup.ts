import type { Translation } from "../types";
import type it from "../it/auth-setup";

export default {
  "auth.setup.title": "Create the first organisation",
  "auth.setup.intro": "Enter the one-time code from keys/setup.code in the server data directory. It lasts one hour. Restart Regia to renew it.",
  "auth.setup.code": "Initial setup code",
  "auth.setup.name": "Organisation",
  "auth.setup.slug": "Permanent identifier",
  "auth.setup.language": "Organisation language",
  "auth.setup.currency": "Base currency (ISO)",
  "auth.setup.admin": "The first account manages the instance and this organisation. Sign in after creation to continue.",
  "auth.setup.sso": "Use the verified corporate sign-in email. The local password follows the instance policy.",
  "auth.setup.password": "Initial password (at least 12 characters)",
  "auth.setup.confirm": "Confirm password",
  "auth.setup.mismatch": "Passwords do not match.",
  "auth.setup.submit": "Create and go to sign-in",
  "errors.auth.setup_denied": "Invalid or expired code, or instance already configured. Reload to check.",
  "errors.auth.setup_fields": "Check your details. Use a password with at least 12 characters and up to 256 bytes."
} satisfies Translation<typeof it>;
