// Audit log labels for work managed from the item page.
import type { Translation } from "../types";
import type it from "../it/configurazione-registro-lavoro-gestibile";

export default {
  "configurazione.audit.action.element.due": "Due date changed",
  "configurazione.audit.action.element.labels": "Labels changed",
  "configurazione.audit.action.element.move_space": "Work moved to another team",
  "configurazione.audit.action.element.change_type": "Work type changed",
  "configurazione.audit.action.element.watcher_add": "Person added to followers",
  "configurazione.audit.action.element.watcher_remove": "Person removed from followers",
  "configurazione.audit.action.work.label_rename": "Label renamed",
  "configurazione.audit.action.work.label_delete": "Label deleted",
  "configurazione.audit.action.testing.run.bug_link": "Existing bug linked to a test step",
  "configurazione.audit.action.testing.run.bug_unlink": "Bug detached from a test step",
} satisfies Translation<typeof it>;
