// Audit labels for field locks by stage (internal/engine/fields_blocchi_config.go).
import type { Translation } from "../types";
import type it from "../it/configurazione-registro-blocchi";

export default {
  "configurazione.audit.action.field.lock": "A field's “editable up to” changed",
  "configurazione.audit.action.field.lock_proposal": "Stage lock proposal decided",
} satisfies Translation<typeof it>;
