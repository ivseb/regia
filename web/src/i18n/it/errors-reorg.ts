import type { Source } from "../types";

export default {
  // Errori delle riorganizzazioni e della storia degli accessi (internal/modules/reorg).
  "errors.validation.reorg.title": "Scrivi un titolo.",
  "errors.validation.reorg.date": "Indica la data.",
  "errors.validation.reorg.moves":
    "Controlla gli spostamenti: ogni unità una volta sola, e un'unità chiusa non si sposta.",
  "errors.validation.reorg.unit": "Un'unità indicata non esiste o è già chiusa.",
  "errors.validation.reorg.status": "In questo stato la riorganizzazione non si cambia.",
  "errors.validation.reorg.cycle": "Uno spostamento metterebbe un'unità sotto sé stessa.",
  "errors.validation.reorg.close_children": "Sposta prima le unità che stanno sotto quella da chiudere.",
} satisfies Source;
