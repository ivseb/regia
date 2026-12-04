import type { Translation } from "../types";
import type it from "../it/errors-ondata-compiti-c";

export default {
  "errors.validation.report.ask_update_no_manager": "There is no PM to ask for an update: add one among the people involved.",
  "errors.validation.report.ask_update_self": "You would be asking yourself: update the status report directly.",
  "errors.validation.report.ask_update_recent": "You already asked for an update in the last hour.",
} satisfies Translation<typeof it>;
