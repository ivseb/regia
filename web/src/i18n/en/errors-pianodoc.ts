// Errors of the document plan and plan templates (internal/modules/pianodoc, internal/modules/projects/modelli_piano.go).
import type { Translation } from "../types";
import type it from "../it/errors-pianodoc";

export default {
  "errors.validation.pianodoc.format": "The file is not a Regia document plan.",
  "errors.validation.pianodoc.too_many": "Too many documents in the plan.",
  "errors.validation.pianodoc.space": "The documents space does not exist.",
  "errors.validation.pianodoc.condition": "The condition is not valid: write \"field: value\".",
  "errors.validation.projects.template_when": "A phase condition is not valid.",
  "errors.validation.pianodoc.role": "The role is not among the project roles.",
  "errors.validation.pianodoc.group": "The group does not exist.",
  "errors.validation.pianodoc.template": "The page template does not exist.",
  "errors.validation.pianodoc.key_format": "The key uses lowercase letters, digits and underscores, starting with a letter.",
  "errors.validation.pianodoc.complete_controlled": "The document has an approver: approval closes it, not the author.",
  "errors.validation.pianodoc.complete_status": "The document cannot be marked complete in this state.",
  "errors.validation.pianodoc.complete_no_version": "Save at least one version of the page before marking it complete.",
  "errors.validation.pianodoc.author_no_review": "The document has no approvers: it does not go to review, mark it complete instead.",
  "errors.validation.pianodoc.author_not_draft": "The document is sent to review from the draft.",
  "errors.validation.pianodoc.author_blocked": "It cannot be sent to review yet: {reasons}.",
  "errors.validation.pianodoc.author_no_version": "Write and save at least one version of the text before sending it to review.",
  "errors.validation.projects.gate_docs_missing": "Phase \"{phase}\" still has {count} documents to complete: {documents}.",
  "errors.validation.projects.template_key": "The template key uses lowercase letters, digits and underscores, starting with a letter.",
  "errors.validation.projects.template_system": "System templates cannot be changed.",
  "errors.validation.projects.deliverable_internal": "This is an internal plan document: follow it from its page.",
  "errors.validation.pianodoc.remind_status": "Only a document still to be written or completed can be reminded.",
  "errors.validation.pianodoc.remind_no_author": "The document has no author to remind: name one among the project people.",
} satisfies Translation<typeof it>;
