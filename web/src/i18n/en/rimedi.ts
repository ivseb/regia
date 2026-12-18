// The vulnerability fix flow (pages/vulnerabilities/Rimedi.tsx, Advisory.tsx;
// internal/modules/devsecops/remedies.go): the advisory, the grouped remedies, the impact card.
import type { Source } from "../types";

export default {
  "rimedi.avviso.leggi": "Read the advisory",
  "rimedi.avviso.leggi_n": "Advisory {n}",
  "rimedi.avviso.senza_descrizione":
    "The scanner did not report a description: the original advisory says what it is about.",

  // The "Prepare the fix" button switched off: why, and where it is unlocked.
  "rimedi.op.spento.none": "Action not yet approved for this application: no action is set up for its service.",
  "rimedi.op.sblocca.prepara": "Go to “Get vulnerabilities ready”",
  "rimedi.op.sblocca.azioni": "Go to the allowed actions",
  // Grouping the "To fix" list by remedy (pages/vulnerabilities/Rimedi.tsx).
  // The same CVE on several packages of the same service: a single row.
  "rimedi.stessa_cve": { one: "Same CVE in another package:", other: "Same CVE in {count} other packages:" },
  // Dependency path (from the SBOM graph) and the impact card of an update.
  "rimedi.percorso.titolo": "How it gets into the service",
  "rimedi.percorso.diretta": "Direct: declared by the service.",
  "rimedi.percorso.transitiva": "Transitive, brought in by",
  "rimedi.percorso.no_sbom": "Path not available: no SBOM of the service contains this package.",
  "rimedi.percorso.no_graph": "Path not available: the SBOM does not report the dependencies.",
  "rimedi.percorso.not_reachable":
    "Path not available: the SBOM does not show the package as reachable from the service.",
  "rimedi.percorso.serve":
    "The pipeline would have to send the SBOM with the dependencies (CycloneDX “dependencies”, SPDX “relationships”): the SBOMs already received do not contain them.",
  "rimedi.ambito.development":
    "The SBOM marks it as a development dependency: it may not end up in the product. Check it.",
  "rimedi.ambito.excluded": "The SBOM marks it as excluded from the product. Check it.",
  "rimedi.ambito.optional": "The SBOM marks it as optional: it may not be needed at runtime. Check it.",
} satisfies Source;
