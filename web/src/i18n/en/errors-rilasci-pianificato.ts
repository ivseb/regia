import type { Translation } from "../types";
import type it from "../it/errors-rilasci-pianificato";

export default {
  "errors.validation.devsecops.plan_in_asset": "This release is part of an asset release: edit it from the asset's “Edit the release”.",
  "errors.validation.devsecops.release_manual_future": "The date is in the future: a release is recorded once it is out.",
  "errors.validation.devsecops.manual_needs_application": "The planned release does not say which application goes out: recording it by hand needs the application.",
  "errors.validation.devsecops.manual_service_required": "The application has several services ({services}): choose which one went out.",
  "errors.validation.devsecops.manual_gate_failed": "The release gate blocks {version} in {environment}: {reasons}",
} satisfies Translation<typeof it>;
