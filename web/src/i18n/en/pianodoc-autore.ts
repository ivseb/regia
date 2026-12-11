// Document plan: change a document's author until it is approved.
import type { Translation } from "../types";
import type it from "../it/pianodoc-autore";

export default {
  "pianodoc.autore.open": "Change author",
  "pianodoc.autore.openAria": "Change the author of {name}",
  "pianodoc.autore.title": "Who writes “{name}”",
  "pianodoc.autore.pickPerson": "Choose the person who writes",
  "pianodoc.autore.pickGroup": "Choose the group that writes",
  "pianodoc.autore.save": "Save the author",
  "pianodoc.history.author": "Author of “{document}” changed",
} satisfies Translation<typeof it>;
