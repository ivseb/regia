import type { Source } from "../types";

export default {
  "connections.delete.label": "Delete",
  "connections.delete.question": "Delete the connection “{name}”? This cannot be undone.",
  "connections.delete.confirm": "Delete the connection",
  "connections.delete.repositories": {
    one: "{count} repository leaves Regia",
    other: "{count} repositories leave Regia",
  },
  "connections.delete.projects": { one: "{count} project leaves Regia", other: "{count} projects leave Regia" },
  "connections.delete.units": { one: "{count} unit leaves Regia", other: "{count} units leave Regia" },
  "connections.delete.services": { one: "{count} service leaves Regia", other: "{count} services leave Regia" },
  "connections.delete.links": {
    one: "{count} link to an application is lost: you will have to redo it if you connect the tool again",
    other: "{count} links to applications are lost: you will have to redo them if you connect the tool again",
  },
  "connections.delete.testSets": {
    one: "{count} test set read from here is deleted",
    other: "{count} test sets read from here are deleted",
  },
  "connections.delete.runs": {
    one: "{count} test run is deleted with its outcome",
    other: "{count} test runs are deleted with their outcomes",
  },
  "connections.delete.defects": {
    one: "{count} defect read from here is deleted",
    other: "{count} defects read from here are deleted",
  },
  "connections.delete.changes": {
    one: "{count} change read from here is deleted",
    other: "{count} changes read from here are deleted",
  },
  "connections.delete.incidents": {
    one: "{count} incident read from here is deleted",
    other: "{count} incidents read from here are deleted",
  },
  "connections.delete.instead": "To change the address or the credentials, just edit them below.",
  "connections.delete.insteadActive":
    "To change the address or the credentials, just edit them below. To only stop reading, untick “Active” and save: nothing is lost.",
} satisfies Source;
