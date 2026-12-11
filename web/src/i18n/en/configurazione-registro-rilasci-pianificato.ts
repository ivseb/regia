import type { Translation } from "../types";
import type it from "../it/configurazione-registro-rilasci-pianificato";

export default {
  "configurazione.audit.action.devsecops.release_plan.update": "Planned release changed",
  "configurazione.audit.action.devsecops.release.manual": "Release declared by hand, without a pipeline",
  "configurazione.audit.action.devsecops.release.change": "Change of a release already out linked or replaced",
  "configurazione.audit.action.devsecops.release.void": "Manual release registration cancelled",
} satisfies Translation<typeof it>;
