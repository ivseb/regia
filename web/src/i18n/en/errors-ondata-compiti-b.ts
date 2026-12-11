import type { Translation } from "../types";
import type it from "../it/errors-ondata-compiti-b";

export default {
  "errors.validation.devsecops.service_unknown": "Unknown service: {service}.",
  "errors.validation.devsecops.change_other_request": "Change {change} is already linked to another request.",
  "errors.validation.devsecops.plan_duplicate": "There is already a planned release {version} in {environment}.",
  "errors.validation.devsecops.asset_release_duplicate": "{asset} already has a release with change {change}: edit that one.",
  "errors.validation.devsecops.asset_release_empty": "Choose at least one application that goes out.",
  "errors.validation.devsecops.asset_version_required": "Enter the version of {name}, or remove it from the release.",
  "errors.validation.devsecops.not_in_asset": "Not part of the asset: {name}.",
  "errors.validation.devsecops.plan_not_open": "The release is no longer planned: it has already arrived from the pipeline or was cancelled.",
  "errors.validation.devsecops.window_order": "The window must end after it starts.",
  "errors.validation.devsecops.item_already_linked": "{key} has already been added by hand to this release.",
  "errors.validation.devsecops.cert_no_releases": "Change {change} has no release yet, neither from the pipeline nor planned: there is nothing to certify.",
  "errors.validation.devsecops.asset_release_out": "Part of the release is already out: the change can no longer be replaced.",
} satisfies Translation<typeof it>;
