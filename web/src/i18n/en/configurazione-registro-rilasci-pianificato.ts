import type { Translation } from "../types";
import type it from "../it/configurazione-registro-rilasci-pianificato";

export default {
  "configurazione.audit.action.devsecops.release_plan.update": "Planned release changed",
  "configurazione.audit.action.devsecops.release.manual": "Release declared by hand, without a pipeline",
} satisfies Translation<typeof it>;
