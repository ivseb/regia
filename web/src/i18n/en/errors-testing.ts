import type { Translation } from "../types";
import type it from "../it/errors-testing";

export default {
  "errors.validation.testing.not_ready": "Test management is not set up in this organization yet.",
  "errors.validation.testing.space_kind": "Test cases live in work spaces.",
  "errors.validation.testing.folder_name": "A folder name cannot contain «/».",
  "errors.validation.testing.folder_exists": "There is already a folder with this name here.",
  "errors.validation.testing.folder_parent": "Invalid folder: it must be in the same space and not inside itself.",
  "errors.validation.testing.folder_depth": "Too many folder levels.",
  "errors.validation.testing.folder_not_empty": "The folder contains cases or subfolders: move them first.",
  "errors.validation.testing.step_action": "Every step needs an action.",
  "errors.validation.testing.too_many_steps": "At most 200 steps.",
  "errors.validation.testing.kind": "Invalid case kind.",
  "errors.validation.testing.application": "The application does not exist.",
  "errors.validation.testing.automation_exists": "There is already a case with this identifier for the application.",
  "errors.validation.testing.version_conflict": "Someone changed the steps in the meantime: reload and try again.",
  "errors.validation.testing.imported": "The case comes from ALM and is read-only.",
  "errors.validation.testing.cover_target": "A case verifies a story, an epic, a bug or a requirement, not another case.",
} satisfies Translation<typeof it>;
