// What was released (release page), release list filter by application, a service's pipelines
// and the application context.
import type { Source } from "../types";

export default {
  // --- Release page: "What was released" ---
  "contesto.rilascio.titolo": "What was released",
  "contesto.rilascio.aiuto": "Everything that changed between the previous release of this service in the same environment and this one, even when the commits do not cite Regia items.",
  "contesto.rilascio.commit.titolo": "Commits",
  "contesto.rilascio.commit.conteggio": { one: "{count} commit", other: "{count} commits" },
  "contesto.rilascio.commit.nessuno": "No commits between release {precedente} and this one.",
  "contesto.rilascio.commit.nessuno_primo": "No commits read up to this release.",
  "contesto.rilascio.commit.no_log": "Regia has not read this service's commits yet: after a full repository sync they will show up here.",
  "contesto.rilascio.commit.parziale": "The list may be incomplete: Regia reads commits from the first sync (at most the last 90 days) and the previous release is older than that, or there is none.",
  "contesto.rilascio.commit.troncato": "Showing the latest {mostrati} of {totale}.",
  "contesto.rilascio.commit.apri": "Open commit {sha}",
  "contesto.rilascio.cve.titolo": "Vulnerabilities compared with {precedente}",
  "contesto.rilascio.cve.titolo_senza": "Vulnerabilities compared with the previous release",
  "contesto.rilascio.cve.riepilogo": "{introdotte} introduced, {chiuse} closed, {invariate} unchanged.",
  "contesto.rilascio.cve.introdotte": "Introduced",
  "contesto.rilascio.cve.chiuse": "Closed",
  "contesto.rilascio.cve.nessuna": "None",
  "contesto.rilascio.cve.altre": "…and {n} more not shown.",
  "contesto.rilascio.cve.correzione": "fixable with {versione}",
  "contesto.rilascio.cve.no_previous": "First release seen for this service in the environment: no previous release to compare vulnerabilities with.",
  "contesto.rilascio.cve.no_previous_scan": "No analysis of the previous version: comparison not available.",
  "contesto.rilascio.cve.no_current_scan": "No analysis of this version: comparison not available.",
  "contesto.rilascio.sbom.titolo": "Packages compared with {precedente}",
  "contesto.rilascio.sbom.titolo_senza": "Packages compared with the previous release",
  "contesto.rilascio.sbom.riepilogo": "{aggiunti} added, {tolti} removed, {cambiati} with a changed version.",
  "contesto.rilascio.sbom.aggiunti": "Added",
  "contesto.rilascio.sbom.tolti": "Removed",
  "contesto.rilascio.sbom.cambiati": "Version changed",
  "contesto.rilascio.sbom.altri": "…and {n} more not shown.",
  "contesto.rilascio.sbom.no_previous": "First release seen for this service in the environment: no previous SBOM to compare packages with.",
  "contesto.rilascio.sbom.no_previous_sbom": "No SBOM of the previous version: comparison not available.",
  "contesto.rilascio.sbom.no_current_sbom": "No SBOM of this version: comparison not available.",

  // --- Elenco dei rilasci: filtro per applicazione ---
  "contesto.filtro.applicazione": "Application",
  "contesto.filtro.tutte": "All applications",
} satisfies Source;
