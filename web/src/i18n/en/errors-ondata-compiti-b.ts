import type { Translation } from "../types";
import type it from "../it/errors-ondata-compiti-b";

export default {
  "errors.validation.devsecops.service_unknown": "Unknown service: {service}.",
  "errors.validation.devsecops.change_other_request": "Change {change} is already linked to another request.",
  "errors.validation.devsecops.plan_duplicate": "There is already a planned release {version} in {environment}.",
  "errors.validation.devsecops.plan_not_open": "The release is no longer planned: it has already arrived from the pipeline or was cancelled.",
  "errors.validation.devsecops.item_already_linked": "{key} has already been added by hand to this release.",
  "errors.validation.devsecops.cert_no_releases": "Change {change} has no release yet, neither from the pipeline nor planned: there is nothing to certify.",
} satisfies Translation<typeof it>;
