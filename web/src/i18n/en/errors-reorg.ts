import type { Source } from "../types";

export default {
  "errors.validation.reorg.title": "Write a title.",
  "errors.validation.reorg.date": "Enter the date.",
  "errors.validation.reorg.moves": "Check the moves: each unit only once, and a closed unit is not moved.",
  "errors.validation.reorg.unit": "One of the units does not exist or is already closed.",
  "errors.validation.reorg.status": "The reorganisation cannot be changed in this state.",
  "errors.validation.reorg.cycle": "A move would put a unit under itself.",
  "errors.validation.reorg.close_children": "First move the units under the one to close.",
} satisfies Source;
