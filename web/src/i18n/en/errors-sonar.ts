import type { Translation } from "../types";
import type it from "../it/errors-sonar";

export default {
  "errors.sonar.project_not_found": "Sonar project not found.",
  "errors.sonar.error": "Sonar returned an error.",
} satisfies Translation<typeof it>;
