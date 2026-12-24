// Traduzione inglese di it/vulnerabilities-kinds.ts: le note sui testi stanno lì.
import type { Source } from "../types";

export default {
  "vulnerabilities.kind.label": "Type",
  "vulnerabilities.kind.all": "All types",
  "vulnerabilities.kind.library": "Libraries",
  "vulnerabilities.kind.image": "Images",
  "vulnerabilities.kind.secret": "Secrets in the code",
  "vulnerabilities.kind.code": "Errors in the code",
  "vulnerabilities.kind.config": "Configurations",
  "vulnerabilities.kind.license": "Licences",
  "vulnerabilities.kind.manual": "Reported by hand",
  "vulnerabilities.validity.valid": "Still works",
  "vulnerabilities.validity.valid.do":
    "Revoke it where it was issued and create a new one, then remove it from the code. Deleting it from the file is not enough: it stays in the history.",
  "vulnerabilities.validity.invalid": "No longer works",
  "vulnerabilities.validity.invalid.do": "Remove it from the code: there is no need to revoke it.",
  "vulnerabilities.validity.unknown": "Not known whether it still works",
  "vulnerabilities.validity.unknown.do":
    "Ask whoever uses it whether it is real. If it is, revoke it; then remove it from the code.",
  "vulnerabilities.kind.must_revoke": "While it works it cannot be accepted as a risk: your rules say so.",
  "vulnerabilities.kind.test": "In a test file: usually it is not real",
  "vulnerabilities.kind.test.do":
    "Check whether any of them is real. For the fake ones choose “False positive”: they will not come back.",
  "vulnerabilities.kind.test.title": {
    one: "A secret in a test file",
    other: "{count} secrets in test files",
  },
  "vulnerabilities.kind.places": { one: "In one place", other: "In {count} places" },
  "vulnerabilities.kind.places.more": { one: "and one more place", other: "and {count} more places" },
  "vulnerabilities.kind.open": "Open in the list",
  "vulnerabilities.kind.open.test": "Say which ones are fake",
  "vulnerabilities.kind.where": "Where",
  "vulnerabilities.kind.expected": "What is needed",
  "vulnerabilities.kind.actual": "What is there",
  "vulnerabilities.kind.platform": "Concerns",
  "vulnerabilities.kind.base_image": "Comes with the base image",
  "vulnerabilities.kind.base_image.update": "Update the base image {image}",
  "vulnerabilities.kind.base_image.files": "Used in {files}",
  "vulnerabilities.kind.base_image.fixes": {
    zero: "None of these problems has a fix yet: consider another image",
    one: "A newer version fixes one of them",
    other: "A newer version fixes {count} of them",
  },
  "vulnerabilities.kind.base_image.only":
    "The package is not in your code: it is fixed by moving to a newer version of the image.",
  "vulnerabilities.kind.tool.not_exploitable": "The tool says it cannot be exploited: confirm it here",
  "vulnerabilities.kind.tool.proposed_not_exploitable": "Someone has proposed marking it as not exploitable",
  "vulnerabilities.kind.tool.confirmed": "Confirmed by those who use the tool",
  "vulnerabilities.kind.tool.urgent": "Marked as urgent by those who use the tool",
} satisfies Source;
