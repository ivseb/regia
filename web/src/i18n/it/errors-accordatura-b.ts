// Errori del modo di consegna dei work package (accordatura B): internal/modules/projects/items.go.
import type { Source } from "../types";

export default {
  "errors.validation.projects.mode_locked_epic": "Il work package ha già un'epic sulla board: il modo di consegna non si cambia.",
  "errors.validation.projects.mode_locked_activities": "Il work package ha già delle attività: il modo di consegna non si cambia.",
} satisfies Source;
