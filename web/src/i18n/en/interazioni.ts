// Interaction fixes (second wave): unsaved-changes warning, durations written in words.
import type { Translation } from "../types";
import type it from "../it/interazioni";

export default {
  "interazioni.nonSalvate": "You have unsaved changes. If you leave this page they will be lost. Leave anyway?",
  "interazioni.durataNonValida": "“{text}” is not a duration: write for example 1h30, 1.5, 2 hours or 45 min.",
} satisfies Translation<typeof it>;
