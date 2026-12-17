import type { Translation } from "../types";
import type it from "../it/errors-primoavvio";

export default {
  "errors.auth.setup_denied": "Invalid or expired code, or instance already configured. Reload to check.",
  "errors.auth.setup_fields": "Check your details. Use a password with at least 12 characters and up to 256 bytes.",
  "errors.validation.avvio.stale": "Someone updated the configuration. Reload the guide to continue."
} satisfies Translation<typeof it>;
