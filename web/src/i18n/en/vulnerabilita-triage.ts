// Vulnerabilities, step 2: «used in attacks worldwide» and EPSS marks, triage (VEX statements), CVE view
// and per-phase clock (pages/Vulnerabilities.tsx, pages/vulnerabilities/, internal/modules/devsecops/vulnvex.go and vulncve.go).
import type { Source } from "../types";

export default {
  // Page tabs and filters.
  "vulnerabilita.vista.per_vulnerabilita": "By vulnerability",
  "vulnerabilita.vista.per_cve": "By CVE",
  "vulnerabilita.filtro.solo_sfruttate": "only those used in attacks worldwide",
  "vulnerabilita.stadio.not_affected": "not affected",
  "vulnerabilita.evento.vex": "declared «not affected» by triage",
  "vulnerabilita.evento.vex_ended": "back to fix: the «not affected» statement no longer applies",

  // Marks next to a vulnerability.
  "vulnerabilita.kev.label": "Used in attacks worldwide",
  "vulnerabilita.kev.title":
    "In the CISA KEV (Known Exploited Vulnerabilities) catalogue: someone has already used it in real attacks. It does not mean it happened to you.",
  "vulnerabilita.kev.spiega":
    "Used in attacks worldwide: it is in the CISA KEV catalogue, so someone has already used it against other systems. It does not mean it happened to you. Fix it before the others, even if its severity looks lower.",
  "vulnerabilita.epss.etichetta": "Likelihood of attack (EPSS)",
  "vulnerabilita.epss.title":
    "Likelihood of attack (EPSS): how likely it is to be exploited in the next 30 days, according to the FIRST EPSS model.",
  "vulnerabilita.epss.breve": "Likelihood of attack {p}",
  "vulnerabilita.epss.valore": "{n}%",
  "vulnerabilita.epss.meno": "less than {n}%",
  "vulnerabilita.risposta.not_affected": "not affected",
  "vulnerabilita.risposta.affected": "affected",
  "vulnerabilita.dettaglio.triage": "Triage",

  // Dashboard indicators.

  // Queue of applications without an owner.

  // Per-phase clock.
  "vulnerabilita.fase.triage": "Triage",
  "vulnerabilita.fase.fix": "Fix",
  "vulnerabilita.fase.approval": "Approval",
  "vulnerabilita.fase.release": "Release",
  "vulnerabilita.durata.lt1h": "less than an hour",
  "vulnerabilita.durata.ore": { one: "{count} hour", other: "{count} hours" },
  "vulnerabilita.durata.giorni": { one: "{count} day", other: "{count} days" },
  "vulnerabilita.fasi.titolo": "Time per phase",
  "vulnerabilita.fasi.in_corso": "(in progress)",
  "vulnerabilita.fasi.ferma": "The clock is stopped: the risk is accepted with an exception.",
  "vulnerabilita.fasi.conclusa": "Done: nothing left to do.",
  "vulnerabilita.fasi.nessun_tempo": "Just found: no time to show yet.",
  "vulnerabilita.fasi.mediane_titolo": "Time per phase (last {days} days)",
  "vulnerabilita.fasi.chiuse": { one: "{count} closed", other: "{count} closed" },
  "vulnerabilita.fasi.spiega":
    "Typical values (medians) of closed vulnerabilities. Triage: from discovery to the first decision. Fix: until «resolved», without waiting for sign-offs. Approval: waiting for a sign-off. Release: from «resolved» until it disappears from production.",
  "vulnerabilita.fasi.critiche48": "Critical closed within 48 hours:",
  "vulnerabilita.fasi.x_su_y": "{x} of {y}",
  "vulnerabilita.fasi.in_tutto": "Overall",
  "vulnerabilita.fasi.col_chiuse": "Closed",
  "vulnerabilita.fasi.col_critiche": "Critical within 48 hours",
  "vulnerabilita.fasi.nessuna_chiusa": "No vulnerability closed in the last {days} days.",

  // CVE view.
  "vulnerabilita.cve.elenco": "List by CVE",
  "vulnerabilita.cve.filtro_triage": "Triage",
  "vulnerabilita.cve.filtro_aperte": "To fix or excluded",
  "vulnerabilita.cve.filtro_senza_triage": "Not triaged",
  "vulnerabilita.cve.filtro_tutte": "All, closed included",
  "vulnerabilita.cve.ordina_urgenza": "Most urgent first",
  "vulnerabilita.cve.ordina_applicazioni": "By affected applications",
  "vulnerabilita.cve.ordina_epss": "By likelihood of attack",
  "vulnerabilita.cve.n_cve": { one: "{count} different CVE", other: "{count} different CVEs" },
  "vulnerabilita.cve.nessuna": "No CVE with these filters.",
  "vulnerabilita.cve.da_correggere": { zero: "Nothing to fix", one: "{count} to fix", other: "{count} to fix" },
  "vulnerabilita.cve.pronte": {
    one: "{count} already fixed, waiting for the release",
    other: "{count} already fixed, waiting for the release",
  },
  "vulnerabilita.cve.in_applicazioni": { one: "in {count} application", other: "in {count} applications" },
  "vulnerabilita.cve.non_ci_riguardano": { one: "{count} not affected", other: "{count} not affected" },
  "vulnerabilita.cve.in_eccezione": { one: "{count} under exception", other: "{count} under exception" },
  "vulnerabilita.cve.chiuse": { one: "{count} closed", other: "{count} closed" },
  "vulnerabilita.cve.dichiarazioni": { one: "{count} statement in force", other: "{count} statements in force" },
  "vulnerabilita.cve.scadute": { zero: "past due", one: "{count} past due", other: "{count} past due" },
  "vulnerabilita.cve.la_prima": "the first on {day}",
  "vulnerabilita.cve.colpite": "Affected applications",
  "vulnerabilita.cve.col_pacchetto": "Package",
  "vulnerabilita.triage_stato.none": "Triage to do",
  "vulnerabilita.triage_stato.partial": "Partly triaged",
  "vulnerabilita.triage_stato.affected": "Affects us",
  "vulnerabilita.triage_stato.not_affected": "Not affected",
  "vulnerabilita.triage_stato.closed": "No triage to do",
  "vulnerabilita.triage.non_serve": "Nothing is open any more: triage is not needed.",
  // How the CVE gets closed: the CVE page (pages/vulnerabilities/PerCVE.tsx).
  "vulnerabilita.cve.come.titolo": "How it gets closed",
  "vulnerabilita.cve.come.spiega":
    "It closes by itself when production no longer has the version that contains it: releasing the fixed version is enough. Below, the fixes and requests that lead there.",
  "vulnerabilita.cve.come.nessuna":
    "No fix or request yet: «Prepare the fix» on the application row asks the CI for one.",
  "vulnerabilita.cve.come.ritirate": {
    one: "{count} withdrawn fix is not shown.",
    other: "{count} withdrawn fixes are not shown.",
  },
  "vulnerabilita.cve.come.richieste": "«Prepare the fix» requests",
  "vulnerabilita.cve.vedi_correzione": "See fix {code}",
  "vulnerabilita.cve.vedi_richiesta": "See request {code}",
  "vulnerabilita.cve.chiusa_dalla_versione": "Closed by version {version}",
  "vulnerabilita.cve.chiusa_dalla_versione_change": "Closed by version {version} ({change})",
  "vulnerabilita.cve.chiusa_da_sola": "Closed by itself: no longer in the reports",

  // Triage form.
  "vulnerabilita.triage.titolo": "Triage: does it affect us?",
  "vulnerabilita.triage.spiega":
    "The answer applies to this CVE also in the reports still to come, until it expires. «Not affected» removes it from the work to do; «affected» confirms it must be fixed.",
  "vulnerabilita.triage.risposta": "The answer",
  "vulnerabilita.triage.non_ci_riguarda": "Not affected",
  "vulnerabilita.triage.ci_riguarda": "Affected: it must be fixed",
  "vulnerabilita.triage.applicazione": "Application",
  "vulnerabilita.triage.scegli": "Choose…",
  "vulnerabilita.triage.tutte": "All applications",
  "vulnerabilita.triage.pacchetto": "Package (optional)",
  "vulnerabilita.triage.tutti_i_pacchetti": "All packages",
  "vulnerabilita.triage.motivo": "Why it does not affect us",
  "vulnerabilita.triage.scegli_motivo": "Choose the reason…",
  "vulnerabilita.triage.nota": "How do you know",
  "vulnerabilita.triage.nota_esempio_na":
    "For example: the vulnerable function is never called, checked in the code on…",
  "vulnerabilita.triage.nota_esempio_a": "For example: the service exposes the vulnerable function on the internet",
  "vulnerabilita.triage.fino_al": "Valid until",
  "vulnerabilita.triage.al_massimo": "At most {days} days, then it is reviewed.",
  "vulnerabilita.triage.vale_per": "Applies to:",
  "vulnerabilita.triage.dichiara": "Declare",
  "vulnerabilita.motivo.component_not_present": "the component is not present",
  "vulnerabilita.motivo.vulnerable_code_not_present": "the vulnerable code is not present",
  "vulnerabilita.motivo.vulnerable_code_not_in_execute_path": "the vulnerable code is never executed",
  "vulnerabilita.motivo.vulnerable_code_cannot_be_controlled_by_adversary": "not reachable by an attacker",
  "vulnerabilita.motivo.inline_mitigations_already_exist": "existing defences already neutralise it",
  "vulnerabilita.ambito.all": "all applications",
  "vulnerabilita.ambito.allPkg": "all applications, only the package {pkg}",
  "vulnerabilita.ambito.app": "{app}",
  "vulnerabilita.ambito.appPkg": "{app}, only the package {pkg}",
  "vulnerabilita.esito.uscite": {
    one: "{code}: one vulnerability left the work to do.",
    other: "{code}: {count} vulnerabilities left the work to do.",
  },
  "vulnerabilita.esito.nessuna":
    "{code}: statement recorded. No vulnerability to fix changes now; it will apply to the next reports.",
  "vulnerabilita.esito.affected": "{code}: recorded that it affects us. The vulnerabilities remain to fix.",
  "vulnerabilita.esito.tornate": {
    one: "{code} withdrawn: one vulnerability is back to fix.",
    other: "{code} withdrawn: {count} vulnerabilities are back to fix.",
  },
  "vulnerabilita.esito.ritirata": "{code} withdrawn.",

  // Statements.
  "vulnerabilita.dichiarazioni.titolo": "Triage statements",
  "vulnerabilita.dichiarazioni.nessuna": "No statement for this CVE.",
  "vulnerabilita.dichiarazione.da": "Written by {who} {when}",
  "vulnerabilita.dichiarazione.fino_al": "until {day}",
  "vulnerabilita.dichiarazione.segue": {
    zero: "no vulnerability follows it now",
    one: "{count} vulnerability follows it",
    other: "{count} vulnerabilities follow it",
  },
  "vulnerabilita.dichiarazione.ritirata_da": "Withdrawn by {who} on {day}",
  "vulnerabilita.dichiarazione.ritira": "Withdraw",
  "vulnerabilita.stato.active": "In force",
  "vulnerabilita.stato.expired": "Expired",
  "vulnerabilita.stato.revoked": "Withdrawn",
  "vulnerabilita.ritiro.titolo": "Withdraw {code}",
  "vulnerabilita.ritiro.spiega": {
    zero: "No vulnerability follows this statement: withdrawing it does not change the work to do.",
    one: "The vulnerability that follows it goes back to fix, with its due date.",
    other: "The {count} vulnerabilities that follow it go back to fix, with their due dates.",
  },
  "vulnerabilita.ritiro.perche": "Why are you withdrawing it",
  "vulnerabilita.ritiro.conferma": "Withdraw the statement",
  "vulnerabilita.registro.titolo": "Triage statements",
  "vulnerabilita.registro.stato": "Statement status",
  "vulnerabilita.registro.nessuna": "No statements. They are written from the «By CVE» view, by opening a CVE.",
} satisfies Source;
