import type { Translation } from "../types";
import type it from "../it/errors-campagna";

export default {
  "errors.validation.campagna.year_taken": "There is already a campaign for the {year} year.",
  "errors.validation.campagna.field_unknown": "The field \"{field}\" does not exist or holds several values: pick a single-value one.",
  "errors.validation.campagna.phases_required": "At least one phase is needed.",
  "errors.validation.campagna.phase_invalid": "Every phase needs a key (lowercase letters, digits, underscore) and a name.",
  "errors.validation.campagna.phase_unknown": "The phase \"{phase}\" does not exist in the campaign.",
  "errors.validation.campagna.phase_dates": "A phase cannot end before it starts.",
  "errors.validation.campagna.closed": "The campaign is closed and can no longer be changed. For a new snapshot, take a new baseline.",
  "errors.validation.campagna.not_open": "The campaign is not open yet.",
  "errors.validation.campagna.already_open": "The campaign is already open.",
  "errors.validation.campagna.close_too_early": "A campaign closes from consolidation onwards: move the phase dates or ask the organization administrator.",
  "errors.validation.campagna.subgroup_without_group": "A subgroup also needs the group.",
  "errors.validation.campagna.not_a_request": "{key} is not a request.",
  "errors.validation.campagna.meeting_required": "Pick the meeting.",
} satisfies Translation<typeof it>;
