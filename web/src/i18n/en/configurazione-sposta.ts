import type { Translation } from "../types";
import type it from "../it/configurazione-sposta";

export default {
  "configurazione.sposta.editorAvviso": {
    one: "{count} request is waiting in {phase} on an earlier version. When you publish, it moves to the new version.",
    other:
      "{count} requests are waiting in {phase} on earlier versions. When you publish, they move to the new version.",
  },
  "configurazione.sposta.anteprimaNota": "The transitions out of this stage change.",
} satisfies Translation<typeof it>;
