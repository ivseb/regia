// Errors of operations outside production (internal/modules/devsecops/ops.go, opsview.go).
import type { Source } from "../types";

export default {
  "errors.validation.devsecops.ops_engine": "This engine is not available.",
  "errors.validation.devsecops.ops_workflow": "Enter the workflow or pipeline file (on GitHub it lives in .github/workflows/, on Gitea in .gitea/workflows/ or .github/workflows/, and ends with .yml).",
  "errors.validation.devsecops.ops_ref": "Enter the branch the action runs on (for example main).",
  "errors.validation.devsecops.ops_integration": "Choose the engine's integration.",
  "errors.validation.devsecops.ops_sha": "Write the full file SHA (40 or 64 hexadecimal characters).",
  "errors.validation.devsecops.ops_finding_closed": "The vulnerability no longer needs fixing.",
  "errors.validation.devsecops.service_archived": "The service is archived: restore it in Configuration to start actions.",
  "errors.validation.devsecops.ops_no_action": "There is no allowed action of this type for this service.",
  "errors.validation.devsecops.ops_read_only": "Regia can only read here: the credential to start runs is missing.",
  "errors.validation.devsecops.ops_not_approved": "Security has not approved this action's file yet.",
  "errors.validation.devsecops.ops_production": "Production only goes through the release gate: Regia does not start actions in production.",
  "errors.validation.devsecops.ops_rate_service": "At most {max} requests per hour for this service: try again later.",
  "errors.validation.devsecops.ops_rate_tenant": "At most {max} requests per hour for the organization: try again later.",
  "errors.validation.devsecops.ops_sha_changed": "The workflow file has changed: security must approve it again before it can run.",
  "errors.validation.devsecops.ops_update_closed": "The update is already closed.",
  "errors.validation.devsecops.ops_update_not_pending": "The update is not waiting for approval: the proposal already exists or Renovate has not found it.",
  "errors.validation.devsecops.ops_checks_not_passed": "Only a ready proposal can be merged, with the checks passed on its latest commit.",
  "errors.validation.devsecops.ops_no_pull": "There is no open pull request on this branch.",
  "errors.validation.devsecops.ops_not_temporary": "Only this application's temporary environments can be shut down from here.",
  "errors.validation.devsecops.ops_update_branch": "The update's branch is not valid: Regia does not pass it to the workflow.",
  "errors.validation.devsecops.ops_closed": "The operation is already closed.",
} satisfies Source;
