// Errors for work managed from the item page (due date, labels, moving, changing type, followers).
import type { Translation } from "../types";
import type it from "../it/errors-lavoro-gestibile";

export default {
  "errors.validation.work.label_exists": "A label named «{name}» already exists.",
  "errors.validation.work.move_same_space": "It is already in space {space}.",
  "errors.validation.work.move_not_team_space": "The destination is not a team space.",
  "errors.validation.work.move_type_not_admitted": "The {space} team does not work with these types: {types}.",
  "errors.validation.work.change_type_parent": "As a {type} it cannot sit under {parent}: detach it first or pick another type.",
  "errors.validation.work.change_type_children": "As a {type} it cannot have the children it has: move or delete them first.",
  "errors.validation.work.change_type_key": "A {type} has a different key: the type cannot be changed from here.",
  "errors.validation.work.change_type_same": "It is already of type {type}.",
  "errors.validation.work.no_matching_phase": "The destination process has no phase like «{phase}»: move it to another phase first.",
  "errors.validation.watcher_cannot_read": "This person cannot read the item: they would not see it.",
  "errors.validation.testing.run_imported": "The run was imported: bugs stay where they are.",
  "errors.validation.testing.not_a_bug": "This item is not a bug.",
  "errors.validation.testing.step_no_bug": "The step has no linked bug.",
} satisfies Translation<typeof it>;
