// Messages for fields locked by stage (internal/engine/fields_blocchi.go).
import type { Translation } from "../types";
import type it from "../it/errors-blocchi";

export default {
  "errors.validation.field_locked":
    "“{field}” is locked: {key} is in “{phase}” and it can be changed up to “{until}”. To change it, take {key} back to “{until}” with “Correct the stage”.",
  "errors.validation.field_locked_requester": "{key} is already in “{phase}”: whoever opened it can edit it only when it is sent back to them in “{until}”.",
  "errors.validation.field_lock_no_proposal": "There is no lock proposal to decide for this type.",
} satisfies Translation<typeof it>;
