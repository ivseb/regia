import type { Source } from "../types";

// Configurazione del gate: la vista d'insieme «che cosa controlla», le versioni delle regole e
// l'impatto di una modifica (verifica di usabilità A5, A6, A7, K14).
export default {
  "configurazione.gatevista.titolo": "Gate di produzione: che cosa controlla",
  "configurazione.gatevista.intro":
    "Ciò che decide se un rilascio passa, in un posto solo. Si legge qui; per cambiare una parte si apre la sua pagina.",
  "configurazione.gatevista.regole": "Regole del gate · {env}",
  "configurazione.gatevista.modificaQui": "Modifica qui sotto",
  "configurazione.gatevista.pipeline": "Controlli della pipeline, per classe di applicazione",
  "configurazione.gatevista.modificaPipeline": "Modifica la politica della pipeline",
  "configurazione.gatevista.vulnerabilita": "Vulnerabilità: soglia e scadenze",
  "configurazione.gatevista.modificaVuln": "Modifica le scadenze",
  "configurazione.gatevista.approva": "Chi approva gli override",
  "configurazione.gatevista.carico": "Carico…",
  "configurazione.gatevista.nonVisibile": "Non hai il permesso di vedere questa parte: ne risponde chi la configura.",
  "configurazione.gatevista.nessunAmbiente": "Nessun ambiente ha ancora regole: il gate lascia passare tutto.",
  "configurazione.gatevista.senzaRegole":
    "{env} non ha regole proprie: valgono quelle di «Tutti gli altri», se ci sono.",
  "configurazione.gatevista.modoGate": "come si comporta il gate",
  "configurazione.gatevista.proposta":
    "Proposta di partenza: non vale finché la politica della pipeline non viene salvata.",
  "configurazione.gatevista.nessuno": "nessuno",
  "configurazione.gatevista.nessunaScadenza": "nessuna scadenza",
  "configurazione.gatevista.giorni": { one: "{count} giorno", other: "{count} giorni" },
  "configurazione.gatevista.giorniDa": "da {a} a {b} giorni",
  "configurazione.gatevista.scadenzeDefault":
    "Scadenze per chiudere le CVE (valori di partenza, mai personalizzati) a seconda della criticità dell'applicazione:",
  "configurazione.gatevista.scadenze": "Scadenze per chiudere le CVE, a seconda della criticità dell'applicazione:",
  "configurazione.gatevista.sev.critical": "critica",
  "configurazione.gatevista.sev.high": "alta",
  "configurazione.gatevista.sev.medium": "media",
  "configurazione.gatevista.sev.low": "bassa",
  "configurazione.gatevista.overrideNo": "Su questo ambiente gli override sono spenti: un blocco non si supera.",
  "configurazione.gatevista.approvano": "Approvano, in sequenza: {nomi}.",
  "configurazione.gatevista.nessunApprovatore":
    "Nessuno è indicato: finché non scegli chi approva, nessun override si può chiedere.",
  "configurazione.gatevista.durata": {
    one: "Un override dura al massimo {count} ora.",
    other: "Un override dura al massimo {count} ore.",
  },

  "configurazione.gatevers.titolo": "Versioni delle regole",
  "configurazione.gatevers.vuoto": "Nessuna versione precedente: le regole non sono mai state cambiate.",
  "configurazione.gatevers.tolta": "regole tolte da {who} il {when}",
  "configurazione.gatevers.override": "override: {stato}",
  "configurazione.gatevers.tornaQuesta": "Torna a questa",
  "configurazione.gatevers.produzione": "produzione",
  "configurazione.gatevers.overrideOn": "consentiti, al massimo {count} ore",
  "configurazione.gatevers.overrideOff": "non consentiti",
  "configurazione.gatevers.modoRiga": "modalità «{mode}»",
  "configurazione.gatevers.nessunaRegola": "nessuna regola",
  "configurazione.gatevers.tocca": {
    zero: "Non tocca nessuna applicazione con installazioni in esercizio.",
    one: "Tocca {count} applicazione con installazioni in esercizio.",
    other: "Tocca {count} applicazioni con installazioni in esercizio.",
  },
  "configurazione.gatevers.toccaJolly": {
    zero: "Vale per gli ambienti senza regole proprie: oggi nessuna applicazione.",
    one: "Vale per gli ambienti senza regole proprie: oggi {count} applicazione.",
    other: "Vale per gli ambienti senza regole proprie: oggi {count} applicazioni.",
  },
} satisfies Source;
