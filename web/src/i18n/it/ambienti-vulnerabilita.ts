// Viste per ambiente nella pagina delle vulnerabilità: «Numeri di», la vista «Per ambiente»
// (pages/vulnerabilita/PerAmbiente.tsx) e le note sulla riga di una vulnerabilità.
import type { Source } from "../types";

export default {
  "ambienti.vuln.numeri_di_tutti": "Numeri di: tutti gli ambienti",
  "ambienti.vuln.numeri_di": "Numeri di: {env}",
  "ambienti.vuln.numeri_di_prod": "Numeri di: {env} (produzione)",
  "ambienti.vuln.spiega_tutti": "Le vulnerabilità da correggere in produzione e quelle che girano ancora in un altro ambiente.",
  "ambienti.vuln.spiega_env": "Solo le vulnerabilità della versione che gira in {env}, comprese quelle già corrette in produzione che lì girano ancora.",
  "ambienti.vuln.vista_non_segue": "Questa vista non distingue gli ambienti: i suoi numeri seguono la produzione.",

  "ambienti.vuln.vista": "Per ambiente",
  "ambienti.vuln.caricamento": "Carico i numeri per ambiente…",
  "ambienti.vuln.nessun_ambiente": "Nessun ambiente ha una versione che ci gira: i numeri per ambiente compariranno con i primi deploy.",

  "ambienti.vuln.riepilogo.titolo": "Ambiente per ambiente",
  "ambienti.vuln.riepilogo.produzione": "produzione",
  "ambienti.vuln.riepilogo.critiche": "critiche",
  "ambienti.vuln.riepilogo.alte": "alte",
  "ambienti.vuln.riepilogo.kev": "sfruttate davvero",
  "ambienti.vuln.riepilogo.correggibili": "critiche correggibili",
  "ambienti.vuln.riepilogo.eccezioni": "eccezioni in vigore",
  "ambienti.vuln.riepilogo.versioni": { one: "{count} versione", other: "{count} versioni" },
  "ambienti.vuln.riepilogo.mai": { one: "{count} mai analizzata", other: "{count} mai analizzate" },
  "ambienti.vuln.riepilogo.vedi": "Vedi l'elenco",
  "ambienti.vuln.riepilogo.stai_guardando": "stai guardando questo",

  "ambienti.vuln.mappa.titolo": "Critiche e alte per team e ambiente",
  "ambienti.vuln.mappa.tocca": "Tocca una cella per vedere l'elenco",
  "ambienti.vuln.mappa.team": "Team",
  "ambienti.vuln.mappa.cella": "{team} in {env}: {critical} critiche, {high} alte. Apri l'elenco",
  "ambienti.vuln.mappa.vuota": "Nessuna critica o alta da correggere con questi filtri.",
  "ambienti.vuln.mappa.legenda": "Più intenso il colore, più critiche da correggere; grigio se ci sono solo alte.",

  "ambienti.vuln.mai.titolo": "Versioni mai analizzate",
  "ambienti.vuln.mai.spiega": "Girano senza nessuna analisi: «mai analizzata» non vuol dire «pulita».",
  "ambienti.vuln.mai.nessuna": "Tutte le versioni che girano hanno almeno un'analisi.",
  "ambienti.vuln.mai.ambiente": "Ambiente",
  "ambienti.vuln.mai.servizio": "Servizio",
  "ambienti.vuln.mai.versione": "Versione",
  "ambienti.vuln.mai.da_quando": "Gira da",
  "ambienti.vuln.mai.suggerimento": "Per farle analizzare, la pipeline deve inviare a Regia il report dello scanner per quella versione.",
  "ambienti.vuln.mai.prepara": "Vedi cosa manca in «Prepara le vulnerabilità»",

  "ambienti.vuln.riga.corretta_in_prod": "non è nella versione in produzione, qui gira",
  "ambienti.vuln.riga.risolta_qui_gira": "segnata come risolta, qui gira ancora",
  "ambienti.vuln.riga.non_gira": "non gira in nessun ambiente noto",
} satisfies Source;
