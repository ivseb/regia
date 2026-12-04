// Per-environment views on the vulnerabilities page: "Figures for", the "By environment" view
// (pages/vulnerabilita/PerAmbiente.tsx) and the notes on a vulnerability row.
import type { Source } from "../types";

export default {
  "ambienti.vuln.numeri_di_tutti": "Figures for: all environments",
  "ambienti.vuln.numeri_di": "Figures for: {env}",
  "ambienti.vuln.numeri_di_prod": "Figures for: {env} (production)",
  "ambienti.vuln.spiega_tutti": "Vulnerabilities to fix in production plus those still running in another environment.",
  "ambienti.vuln.spiega_env": "Only vulnerabilities in the version running in {env}, including those already fixed in production that still run there.",
  "ambienti.vuln.vista_non_segue": "This view does not tell environments apart: its figures follow production.",

  "ambienti.vuln.vista": "By environment",
  "ambienti.vuln.caricamento": "Loading figures by environment…",
  "ambienti.vuln.nessun_ambiente": "No environment has a running version yet: figures by environment will appear with the first deployments.",

  "ambienti.vuln.riepilogo.titolo": "Environment by environment",
  "ambienti.vuln.riepilogo.produzione": "production",
  "ambienti.vuln.riepilogo.critiche": "critical",
  "ambienti.vuln.riepilogo.alte": "high",
  "ambienti.vuln.riepilogo.kev": "actually exploited",
  "ambienti.vuln.riepilogo.correggibili": "fixable critical",
  "ambienti.vuln.riepilogo.eccezioni": "exceptions in force",
  "ambienti.vuln.riepilogo.versioni": { one: "{count} version", other: "{count} versions" },
  "ambienti.vuln.riepilogo.mai": { one: "{count} never analysed", other: "{count} never analysed" },
  "ambienti.vuln.riepilogo.vedi": "See the list",
  "ambienti.vuln.riepilogo.stai_guardando": "you are looking at this one",

  "ambienti.vuln.mappa.titolo": "Critical and high by team and environment",
  "ambienti.vuln.mappa.tocca": "Tap a cell to see the list",
  "ambienti.vuln.mappa.team": "Team",
  "ambienti.vuln.mappa.cella": "{team} in {env}: {critical} critical, {high} high. Open the list",
  "ambienti.vuln.mappa.vuota": "No critical or high vulnerabilities to fix with these filters.",
  "ambienti.vuln.mappa.legenda": "The stronger the colour, the more critical ones to fix; grey when there are only high ones.",

  "ambienti.vuln.mai.titolo": "Versions never analysed",
  "ambienti.vuln.mai.spiega": "They run without any analysis: \"never analysed\" does not mean \"clean\".",
  "ambienti.vuln.mai.nessuna": "Every running version has at least one analysis.",
  "ambienti.vuln.mai.ambiente": "Environment",
  "ambienti.vuln.mai.servizio": "Service",
  "ambienti.vuln.mai.versione": "Version",
  "ambienti.vuln.mai.da_quando": "Running since",
  "ambienti.vuln.mai.suggerimento": "To get them analysed, the pipeline must send Regia the scanner report for that version.",
  "ambienti.vuln.mai.prepara": "See what is missing in \"Get vulnerabilities ready\"",

  "ambienti.vuln.riga.corretta_in_prod": "not in the production version, running here",
  "ambienti.vuln.riga.risolta_qui_gira": "marked as resolved, still running here",
  "ambienti.vuln.riga.non_gira": "not running in any known environment",
} satisfies Source;
