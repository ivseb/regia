// Errors of administrator actions on someone else's behalf (internal/engine/ufficio.go).
import type { Translation } from "../types";
import type it from "../it/errors-ufficio";

export default {
  "errors.validation.by_admin_reason": "You are acting as administrator: write why. It stays in the history and whoever had to act reads it ({who}).",
} satisfies Translation<typeof it>;
