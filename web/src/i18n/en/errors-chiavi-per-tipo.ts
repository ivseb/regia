// Errori delle chiavi con prefisso per tipo (engine/chiavi.go): i prefissi non sono chiavi di spazio.
import type { Translation } from "../types";
import type it from "../it/errors-chiavi-per-tipo";

export default {
  "errors.validation.space_key_reserved": "The key {key} is reserved: it is the key prefix of an item type (e.g. WP-3, TC-12). Choose another one.",
} satisfies Translation<typeof it>;
