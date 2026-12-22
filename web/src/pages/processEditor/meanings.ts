// Testi dei significati di fase (internal/engine/core/meaning.go): nome e spiegazione, per chiave.
import type { Key } from "../../i18n/core";

export const MEANING_NAME: Record<string, Key> = {
  draft: "settings.meaning.draft",
  submitted: "settings.meaning.submitted",
  taken_on: "settings.meaning.taken_on",
  assessment: "settings.meaning.assessment",
  priority: "settings.meaning.priority",
  approval: "settings.meaning.approval",
  approved: "settings.meaning.approved",
  execution: "settings.meaning.execution",
  planning: "settings.meaning.planning",
  closure: "settings.meaning.closure",
  accepted: "settings.meaning.accepted",
};

export const MEANING_HELP: Record<string, Key> = {
  draft: "settings.meaning.draft.help",
  submitted: "settings.meaning.submitted.help",
  taken_on: "settings.meaning.taken_on.help",
  assessment: "settings.meaning.assessment.help",
  priority: "settings.meaning.priority.help",
  approval: "settings.meaning.approval.help",
  approved: "settings.meaning.approved.help",
  execution: "settings.meaning.execution.help",
  planning: "settings.meaning.planning.help",
  closure: "settings.meaning.closure.help",
  accepted: "settings.meaning.accepted.help",
};
