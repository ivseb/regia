// The vulnerability fix flow (pages/vulnerabilita/Rimedi.tsx, Avviso.tsx;
// internal/modules/devsecops/remedies.go): the advisory, the grouped remedies, the impact card.
import type { Source } from "../types";

export default {
  "rimedi.avviso.leggi": "Read the advisory",
  "rimedi.avviso.leggi_n": "Advisory {n}",
  "rimedi.avviso.senza_descrizione": "The scanner did not report a description: the original advisory says what it is about.",

  // The "Prepare the fix" button switched off: why, and where it is unlocked.
  "rimedi.op.spento.none": "Action not yet approved for this application: no action is set up for its service.",
  "rimedi.op.sblocca.prepara": "Go to “Get vulnerabilities ready”",
  "rimedi.op.sblocca.azioni": "Go to the allowed actions",
  // Grouping the "To fix" list by remedy (pages/vulnerabilita/Rimedi.tsx).
  "rimedi.raggruppa.titolo": "Group",
  "rimedi.raggruppa.per_vulnerabilita": "By vulnerability",
  "rimedi.raggruppa.per_rimedio": "By remedy",
  "rimedi.titolo": "What to fix",
  "rimedi.spiega": "The vulnerabilities to fix, grouped by the change that closes them: a single change can close many. An image is rebuilt, a library is moved to the lowest version that closes all its vulnerabilities, the rest has to be decided.",
  "rimedi.nessuno": "No change to make with these filters.",
  "rimedi.riepilogo": { zero: "No change closes anything.", one: "{count} change closes {chiuse} vulnerabilities.", other: "{count} changes close {chiuse} vulnerabilities." },
  "rimedi.riepilogo_da_decidere": { one: "{count} has no fix available and must be decided.", other: "{count} have no fix available and must be decided." },
  "rimedi.troncato": "There are more vulnerabilities than can be read here: narrow the filters to see them all.",
  "rimedi.tipo.image": "Rebuild the base image",
  "rimedi.tipo.library": "Update {pkg}",
  "rimedi.tipo.no_fix": "No fix for {pkg}",
  "rimedi.tipo.no_fix_immagine": "No fix for the system packages",
  "rimedi.sotto.image": { one: "{count} system package, fixed in newer versions of the image", other: "{count} system packages, fixed in newer versions of the image" },
  "rimedi.sotto.library": "from {da} to {a}",
  "rimedi.sotto.library_senza": "up to {a}",
  "rimedi.sotto.no_fix": "To be decided: exception or mitigation",
  "rimedi.salto.patch": "Patch jump",
  "rimedi.salto.minor": "Minor jump",
  "rimedi.salto.major": "MAJOR jump: may break compatibility",
  "rimedi.salto.unknown": "Jump cannot be classified",
  "rimedi.chiude": { one: "Closes {count} vulnerability", other: "A single change closes {count} vulnerabilities" },
  "rimedi.chiude.no_fix": { one: "{count} vulnerability without a fix", other: "{count} vulnerabilities without a fix" },
  "rimedi.scaduta": "Overdue since",
  "rimedi.scade": "Due on",
  "rimedi.cve_chiuse": "Vulnerabilities closed",
  "rimedi.altre_cve": { one: "and {count} more", other: "and {count} more" },
  "rimedi.pacchetti_di_sistema": "System packages involved",
  // The same CVE on several packages of the same service: a single row.
  "rimedi.stessa_cve": { one: "Same CVE in another package:", other: "Same CVE in {count} other packages:" },
} satisfies Source;
