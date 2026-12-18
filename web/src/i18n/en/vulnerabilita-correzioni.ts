// Vulnerabilities, step 3: judged fixes (pages/vulnerabilita/Correzioni.tsx and PoliticaCorrezioni.tsx,
// indicators and events in pages/Vulnerabilities.tsx; internal/modules/devsecops/fixes.go and fixview.go).
import type { Source } from "../types";

export default {
  // Events in a vulnerability's history.
  "vulnerabilita.evento.fix_attempt": "fix attempt received",
  "vulnerabilita.evento.fix_decision": "fix signed off or rejected",
  "vulnerabilita.evento.fix_withdrawn": "fix withdrawn",

  // The view and the list.
  "vulnerabilita.fx.titolo": "Fixes",
  "vulnerabilita.fx.elenco": "List of fixes",
  "vulnerabilita.fx.spiega":
    "Fixes proposed by the CI fixer. Regia judges them: green goes through on its own, yellow and red wait for a sign-off, and the release of the new version stays blocked until it comes. If a fix breaks something, withdraw it.",
  "vulnerabilita.fx.filtro.titolo": "Fix status",
  "vulnerabilita.fx.filtro.open": "In progress",
  "vulnerabilita.fx.filtro.pending": "To sign off",
  "vulnerabilita.fx.filtro.withdrawn": "Withdrawn",
  "vulnerabilita.fx.filtro.all": "All",
  "vulnerabilita.fx.n_correzioni": { one: "{count} fix", other: "{count} fixes" },
  "vulnerabilita.fx.nessuna": "No fixes match these filters.",
  "vulnerabilita.fx.nessuna_da_firmare": "No fix is waiting for a sign-off.",
  "vulnerabilita.fx.corregge": { one: "fixes {count} vulnerability", other: "fixes {count} vulnerabilities" },
  "vulnerabilita.fx.corregge_cve": "fixes {cves}",

  // Verdict.
  "vulnerabilita.fx.verdetto.etichetta": "Verdict",
  "vulnerabilita.fx.verdetto.titolo": "Verdict",
  "vulnerabilita.fx.verdetto.green": "green",
  "vulnerabilita.fx.verdetto.yellow": "yellow",
  "vulnerabilita.fx.verdetto.red": "red",
  "vulnerabilita.fx.verdetto.nessun_motivo": "Nothing to report: the fix follows the policy.",

  // Fix status.
  "vulnerabilita.fx.stato.proposed": "proposed",
  "vulnerabilita.fx.stato.ready": "ready",
  "vulnerabilita.fx.stato.merged": "merged into the main branch",
  "vulnerabilita.fx.stato.released": "released",
  "vulnerabilita.fx.stato.failed": "failed",
  "vulnerabilita.fx.stato.abandoned": "abandoned",
  "vulnerabilita.fx.stato.withdrawn": "withdrawn",

  // Approaches (for the policy) and how a library was moved (in the technical details).
  "vulnerabilita.fx.strada.update": "Update",
  "vulnerabilita.fx.strada.major": "New major version",
  "vulnerabilita.fx.strada.override": "Forcing an indirect dependency",
  "vulnerabilita.fx.strada.none": "No library changed",
  "vulnerabilita.fx.mossa.lockfile": "updated in the lock file only",
  "vulnerabilita.fx.mossa.direct": "updated directly",
  "vulnerabilita.fx.mossa.parent": "updated the library that uses it",
  "vulnerabilita.fx.mossa.major": "new major version",
  "vulnerabilita.fx.mossa.override": "forced (override)",
  "vulnerabilita.fx.mossa.base_image": "new base image",
  "vulnerabilita.fx.mossa.os_packages": "operating system packages",
  "vulnerabilita.fx.mossa.remove": "removed",
  "vulnerabilita.fx.mossa.undeclared": "changed without saying so",

  // Sign-off.
  "vulnerabilita.fx.firma.pending": "to be signed off by {who} ({done} of {needed})",
  "vulnerabilita.fx.firma.who.security": "the security team",
  "vulnerabilita.fx.firma.who.security_or_lead": "the security team or the application lead",
  "vulnerabilita.fx.firma.rejected": "rejected",
  "vulnerabilita.fx.firma.signed": "signed off",
  "vulnerabilita.fx.firma.none": "no sign-off needed",
  "vulnerabilita.fx.firma.titolo": "Sign off {code}",
  "vulnerabilita.fx.firma.spiega":
    "By signing off you say the fix ({verdict}) can go ahead: the release of the new version is no longer blocked by this fix.",
  "vulnerabilita.fx.firma.nota": "Note (optional)",
  "vulnerabilita.fx.firma.conferma": "Sign off",
  "vulnerabilita.fx.respingi.titolo": "Reject {code}",
  "vulnerabilita.fx.respingi.spiega":
    "A rejected fix is not released: the release of the new version stays blocked. Whoever redoes it will read your note.",
  "vulnerabilita.fx.respingi.perche": "Why you reject it",
  "vulnerabilita.fx.respingi.conferma": "Reject",
  "vulnerabilita.fx.chi_firma.red": "A red fix is signed off by security.",
  "vulnerabilita.fx.chi_firma.yellow":
    "This fix is signed off by security or, if the policy allows it, by the team lead.",
  "vulnerabilita.fx.firme.titolo": "Sign-offs",
  "vulnerabilita.fx.firme.firmata": "Signed off",
  "vulnerabilita.fx.firme.respinta": "Rejected",
  "vulnerabilita.fx.firme.da": "by {who}, {when}",
  "vulnerabilita.fx.firme.livello": "verdict {level}",
  "vulnerabilita.fx.ritirata.da": "Withdrawn by {who} on {day}",

  // Actions and outcomes.
  "vulnerabilita.fx.azione.firma": "Sign off",
  "vulnerabilita.fx.azione.respingi": "Reject",
  "vulnerabilita.fx.azione.ritira": "Withdraw",
  "vulnerabilita.fx.ritira.titolo": "Withdraw {code}",
  "vulnerabilita.fx.ritira.spiega":
    "Withdraw a fix that broke something or should no longer be released. The fixer will not bring it back.",
  "vulnerabilita.fx.ritira.conta":
    "It counts among the withdrawn fixes on the dashboard. The vulnerabilities it fixed do not close because of this: if production rolls back, the reports reopen them on their own.",
  "vulnerabilita.fx.ritira.perche": "What broke",
  "vulnerabilita.fx.ritira.esempio": "For example: after the release, checkout does not respond.",
  "vulnerabilita.fx.ritira.conferma": "Withdraw the fix",
  "vulnerabilita.fx.esito.firmata": "{code} signed off.",
  "vulnerabilita.fx.esito.manca": {
    one: "{code}: sign-off recorded, {count} more needed.",
    other: "{code}: sign-off recorded, {count} more needed.",
  },
  "vulnerabilita.fx.esito.respinta": "{code} rejected.",
  "vulnerabilita.fx.esito.ritirata": "{code} withdrawn.",

  // Detail.
  "vulnerabilita.fx.tempo.titolo": "Timeline",
  "vulnerabilita.fx.tempo.da_fare": "To do:",
  "vulnerabilita.fx.vulnerabilita.titolo": "Vulnerabilities it fixes",
  "vulnerabilita.fx.vulnerabilita.nessuna": "The fixer did not list any vulnerabilities.",
  "vulnerabilita.fx.vulnerabilita.non_trovate": "None among those Regia tracks: {cves}",

  // Technical details.
  "vulnerabilita.fx.tecnici.titolo": "Technical details",
  "vulnerabilita.fx.tecnici.ramo": "Branch",
  "vulnerabilita.fx.tecnici.correttore": "Fixer",
  "vulnerabilita.fx.tecnici.proposta": "Change request",
  "vulnerabilita.fx.tecnici.apri_proposta": "Open the change request",
  "vulnerabilita.fx.tecnici.riassunto": "Summary",
  "vulnerabilita.fx.tecnici.prove": "Automated tests",
  "vulnerabilita.fx.tecnici.non_misurate": "not measured",
  "vulnerabilita.fx.tecnici.prima_dopo": "{before} before, {after} after",
  "vulnerabilita.fx.tecnici.copertura": "Test coverage",
  "vulnerabilita.fx.tecnici.non_misurata": "not measured",
  "vulnerabilita.fx.tecnici.copertura_valori": "{before}% before, {after}% after",
  "vulnerabilita.fx.tecnici.punti_persi": "{n} points lost",
  "vulnerabilita.fx.tecnici.codice": "Application code",
  "vulnerabilita.fx.tecnici.nessun_codice": "not touched",
  "vulnerabilita.fx.tecnici.righe": {
    one: "{count} line changed in {files} files",
    other: "{count} lines changed in {files} files",
  },
  "vulnerabilita.fx.tecnici.rimaste": "Vulnerabilities left",
  "vulnerabilita.fx.tecnici.override": "Overrides left",
  "vulnerabilita.fx.tecnici.librerie": "Libraries changed",
  "vulnerabilita.fx.tecnici.libreria": "Library",
  "vulnerabilita.fx.tecnici.da_a": "Version",
  "vulnerabilita.fx.tecnici.strada": "How",
  "vulnerabilita.fx.tecnici.strato": "Where",
  "vulnerabilita.fx.tecnici.tramite": "via {parent}",
  "vulnerabilita.fx.tecnici.immagine": "image",
  "vulnerabilita.fx.tecnici.applicazione": "application",
  "vulnerabilita.fx.tecnici.controlli": "CI checks",
  "vulnerabilita.fx.tecnici.controllo": "Check",
  "vulnerabilita.fx.tecnici.prima": "Before",
  "vulnerabilita.fx.tecnici.dopo": "After",
  "vulnerabilita.fx.controllo.passed": "passed",
  "vulnerabilita.fx.controllo.failed": "failed",
  "vulnerabilita.fx.controllo.skipped": "skipped",

  // Overrides to remove.
  "vulnerabilita.fx.debito.titolo": "Overrides to remove",
  "vulnerabilita.fx.debito.spiega":
    "Forced indirect dependencies that made it into the main branch and have not been removed yet. Remove them when the library that uses them is updated: the debt closes when a fixer report says they are gone.",
  "vulnerabilita.fx.debito.n": { one: "{count} to remove", other: "{count} to remove" },
  "vulnerabilita.fx.debito.nessuno": "No overrides to remove.",
  "vulnerabilita.fx.debito.pacchetto": "Forced library",
  "vulnerabilita.fx.debito.aperto_da": "Opened by",
  "vulnerabilita.fx.debito.da_quanto": "For how long",
  "vulnerabilita.fx.debito.giorni": { one: "{count} day", other: "{count} days" },

  // Dashboard indicators.

  // Policy (Settings › Vulnerabilities).
  "vulnerabilita.fx.politica.titolo": "Fixes: when a sign-off is needed",
  "vulnerabilita.fx.politica.predefinita": "starting values, not saved yet",
  "vulnerabilita.fx.politica.spiega":
    "The CI fixer sends a report for every fix attempt. Regia gives it a verdict: green goes through on its own, yellow and red wait for a sign-off before release. The verdict starts from this table (how the library was fixed and how critical the application is) and goes up if the thresholds below are not met.",
  "vulnerabilita.fx.politica.tabella": "Starting verdict by fix approach and application criticality",
  "vulnerabilita.fx.politica.strada_criticita": "Approach / criticality",
  "vulnerabilita.fx.politica.cella": "{strada}, criticality {criticita}",
  "vulnerabilita.fx.politica.update_hint": "the library moves to a compatible version",
  "vulnerabilita.fx.politica.major_hint": "the library changes major version and may behave differently",
  "vulnerabilita.fx.politica.override_hint": "a version is forced on a library used by another one (override)",
  "vulnerabilita.fx.politica.legenda":
    "Green: goes through without a sign-off. Yellow: one sign-off. Red: signed off by security. Applications without a criticality count as «medium».",
  "vulnerabilita.fx.politica.copertura": "Test coverage that can be lost",
  "vulnerabilita.fx.politica.punti": "points",
  "vulnerabilita.fx.politica.copertura_hint": "Beyond that, the fix turns red.",
  "vulnerabilita.fx.politica.righe": "Application code that can change while staying green",
  "vulnerabilita.fx.politica.righe_unita": "lines",
  "vulnerabilita.fx.politica.righe_hint": "Beyond that, the fix turns at least yellow.",
  "vulnerabilita.fx.politica.prove": "Require tests before and after",
  "vulnerabilita.fx.politica.prove_hint":
    "Without the number of tests measured before and after the fix, the verdict is at least yellow.",
  "vulnerabilita.fx.politica.due_firme": "Red needs two sign-offs",
  "vulnerabilita.fx.politica.due_firme_hint": "Two different people from security.",
  "vulnerabilita.fx.politica.chi_firma": "Who signs off yellow",
  "vulnerabilita.fx.politica.solo_sicurezza": "security only",
  "vulnerabilita.fx.politica.anche_referente": "also the lead of the team that owns the application",
  "vulnerabilita.fx.politica.rosso_sicurezza": "Red is always signed off by security.",
  "vulnerabilita.fx.politica.sola_lettura": "Only those who configure DevSecOps can change this policy.",
  "vulnerabilita.fx.politica.salva": "Save and re-evaluate fixes in progress",
  "vulnerabilita.fx.politica.salvata": {
    one: "Saved: {count} fix re-evaluated.",
    other: "Saved: {count} fixes re-evaluated.",
  },
} satisfies Source;
