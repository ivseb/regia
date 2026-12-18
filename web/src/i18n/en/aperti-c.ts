import type { Translation } from "../types";
import type it from "../it/aperti-c";

export default {
  "aperti.c.drag.handle":
    "Drag {key} to move it in the ranking (now at position {n}). With the keyboard, use the arrows.",
  "aperti.c.drag.refused": "{key} stays where it is. {why}",
  "aperti.c.drag.dismiss": "Dismiss the notice",
} satisfies Translation<typeof it>;
