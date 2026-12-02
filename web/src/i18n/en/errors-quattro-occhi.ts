import type { Translation } from "../types";
import type it from "../it/errors-quattro-occhi";

export default {
  "errors.quattro_occhi.closed": "The change has already been decided or withdrawn.",
  "errors.quattro_occhi.stale": "The object changed after this change was prepared, so it is no longer valid. Prepare it again.",
  "errors.validation.quattro_occhi.kind": "This sensitive change does not exist.",
  "errors.validation.quattro_occhi.payload": "The proposal cannot be read. Prepare it again.",
} satisfies Translation<typeof it>;
