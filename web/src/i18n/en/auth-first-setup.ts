// Traduzione inglese di it/auth-first-setup.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/auth-first-setup";

export default {
  "auth.setup.admin":
    "The first account manages the instance and this organisation. Sign in after creation to continue.",
  "auth.setup.code": "Initial setup code",
  "auth.setup.confirm": "Confirm password",
  "auth.setup.currency": "Base currency (ISO)",
  "auth.setup.intro":
    "Enter the one-time code from keys/setup.code in the server data directory. It lasts one hour. Restart Regia to renew it.",
  "auth.setup.language": "Organisation language",
  "auth.setup.mismatch": "Passwords do not match.",
  "auth.setup.name": "Organisation",
  "auth.setup.password": "Initial password (at least 12 characters)",
  "auth.setup.slug": "Permanent identifier",
  "auth.setup.sso": "Use the verified corporate sign-in email. The local password follows the instance policy.",
  "auth.setup.submit": "Create and go to sign-in",
  "auth.setup.title": "Create the first organisation",
} satisfies Translation<typeof it>;
