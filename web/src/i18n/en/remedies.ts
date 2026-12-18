// Traduzione inglese di it/remedies.ts: le note sui testi stanno lì.
import type { Source } from "../types";

export default {
  "remedies.avviso.leggi": "Read the advisory",
  "remedies.avviso.leggi_n": "Advisory {n}",
  "remedies.avviso.senza_descrizione":
    "The scanner did not report a description: the original advisory says what it is about.",

  "remedies.op.spento.none": "Action not yet approved for this application: no action is set up for its service.",
  "remedies.op.sblocca.prepara": "Go to “Get vulnerabilities ready”",
  "remedies.op.sblocca.azioni": "Go to the allowed actions",
  "remedies.stessa_cve": { one: "Same CVE in another package:", other: "Same CVE in {count} other packages:" },
  "remedies.percorso.titolo": "How it gets into the service",
  "remedies.percorso.diretta": "Direct: declared by the service.",
  "remedies.percorso.transitiva": "Transitive, brought in by",
  "remedies.percorso.no_sbom": "Path not available: no SBOM of the service contains this package.",
  "remedies.percorso.no_graph": "Path not available: the SBOM does not report the dependencies.",
  "remedies.percorso.not_reachable":
    "Path not available: the SBOM does not show the package as reachable from the service.",
  "remedies.percorso.serve":
    "The pipeline would have to send the SBOM with the dependencies (CycloneDX “dependencies”, SPDX “relationships”): the SBOMs already received do not contain them.",
  "remedies.ambito.development":
    "The SBOM marks it as a development dependency: it may not end up in the product. Check it.",
  "remedies.ambito.excluded": "The SBOM marks it as excluded from the product. Check it.",
  "remedies.ambito.optional": "The SBOM marks it as optional: it may not be needed at runtime. Check it.",
} satisfies Source;
