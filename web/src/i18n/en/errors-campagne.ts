// Errors of governed Renovate and campaigns (internal/modules/devsecops/renovate.go, campaigns.go;
// internal/api/devsecops_campaign.go, connectors/github/renovate.go).
import type { Source } from "../types";

export default {
  "errors.validation.devsecops.renovate_classes": "Set stability days and automerge for every criticality.",
  "errors.validation.devsecops.renovate_days": "Stability days range from 0 to {max}.",
  "errors.validation.devsecops.renovate_automerge_critical": "On critical applications no update merges by itself.",
  "errors.validation.devsecops.renovate_timezone": "Invalid time zone (for example Europe/Rome).",
  "errors.validation.devsecops.renovate_config_too_big": "The Renovate configuration file is too large.",
  "errors.validation.devsecops.updates_too_many": "At most {max} updates per submission.",
  "errors.validation.devsecops.update_ref": "Update {item}: the reference is required (the branch or the pull request number).",
  "errors.validation.devsecops.update_impact": "Update {item}: the impact numbers must be between 0 and {max}.",
  "errors.validation.devsecops.update_state": "Update {item}: the state “{state}” is not valid (open or pending_approval).",
  "errors.validation.devsecops.recipe_strategy": "Invalid path (lockfile, direct, parent, major, override, base_image, os_packages, remove).",
  "errors.validation.devsecops.recipe_parent": "For an indirect dependency, name the parent that brings it in.",
  "errors.validation.devsecops.campaign_subject": "Enter the CVE or the vulnerable package.",
  "errors.validation.devsecops.campaign_due": "The deadline must be between today and one year from now.",
  "errors.validation.devsecops.campaign_no_targets": "No service has this vulnerability to fix: there is nothing to coordinate.",
  "errors.validation.devsecops.campaign_upstream": "The upstream service does not exist.",
  "errors.validation.devsecops.campaign_closed": "The campaign is already closed.",
  "errors.validation.devsecops.campaign_close_note": { one: "{count} target is not closed yet: explain why you are closing anyway.", other: "{count} targets are not closed yet: explain why you are closing anyway." },
  "errors.renovate.no_connector": "No connector can read or write this repository: copy the file and open the pull request by hand.",
  "errors.renovate.aligned": "The repository already has this configuration: there is nothing to propose.",
  "errors.renovate.no_write": "The connector is not allowed to write to the repository: copy the file and open the pull request by hand.",
  "errors.renovate.github": "GitHub did not accept the request.",
} satisfies Source;
