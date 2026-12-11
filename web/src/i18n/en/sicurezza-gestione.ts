// Security tests: complete test data, application of findings, owner and due date of preparation items
// (pages/sicurezza/TestSicurezza.tsx).
import type { Source } from "../types";

export default {
  "sicurezza.edit.noProject": "No project",
  "sicurezza.edit.searchProject": "Search the project",
  "sicurezza.edit.needApp": "At least one application to test is needed.",
  "sicurezza.edit.versionOf": "Version tested of {name}",
  "sicurezza.edit.newApp": "new application",
  "sicurezza.findings.application": "Application",
  "sicurezza.findings.chooseApp": "Choose the application",
  "sicurezza.findings.needApp": "The test covers several applications: choose which one each finding refers to.",
  "sicurezza.checklist.edit": "Edit",
  "sicurezza.checklist.editAria": "Edit owner and due date of \"{item}\"",
  "sicurezza.checklist.responsible": "Owner",
  "sicurezza.checklist.nobody": "Nobody",
  "sicurezza.checklist.dueLabel": "Due on",
  "sicurezza.checklist.saveItem": "Save",
  "sicurezza.checklist.cancel": "Cancel",
  "sicurezza.checklist.remove": "Remove the item",
  "sicurezza.checklist.removeTitle": "Remove the item \"{item}\"?",
  "sicurezza.checklist.removeText": "The item disappears from this test's preparation.",
  "sicurezza.checklist.removeDone": "The item is already ticked: removing it loses who did it and when.",
  "sicurezza.checklist.removeYes": "Yes, remove the item",
  "sicurezza.checklist.removeNo": "Keep it",
} satisfies Source;
