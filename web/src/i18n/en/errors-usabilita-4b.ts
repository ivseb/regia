// Fourth usability wave (4B) messages: reported risks, handover, element deletion and team archiving.
import type { Translation } from "../types";
import type it from "../it/errors-usabilita-4b";

export default {
  "errors.validation.risk.report_fields": "Whoever reports a risk gives title, description, category, inherent assessment and what is exposed: the risk manager decides owner, residual risk and treatment.",
  "errors.validation.risk.report_controls": "The risk manager links the controls that mitigate the risk.",
  "errors.validation.handover.to": "Choose another active person to hand over to.",
  "errors.validation.element.delete_type": "{type} can't be deleted here: close it through its process.",
  "errors.validation.element.delete_history": "{key} has a history: it can't be deleted, close it through its process.",
  "errors.validation.team.archive_apps": { one: "The team owns {count} application: move it to another team first.", other: "The team owns {count} applications: move them to another team first." },
} satisfies Translation<typeof it>;
