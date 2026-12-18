import type { Source } from "../types";

// Configurazione del gate: la vista d'insieme «che cosa controlla», le versioni delle regole e
// l'impatto di una modifica.
export default {
  "settings.gatevista.titolo": "Gate di produzione: che cosa controlla",
  "settings.gatevista.intro":
    "Ciò che decide se un rilascio passa, in un posto solo. Si legge qui; per cambiare una parte si apre la sua pagina.",
  "settings.gatevista.regole": "Regole del gate · {env}",
  "settings.gatevista.modificaQui": "Modifica qui sotto",
  "settings.gatevista.pipeline": "Controlli della pipeline, per classe di applicazione",
  "settings.gatevista.modificaPipeline": "Modifica la politica della pipeline",
  "settings.gatevista.vulnerabilita": "Vulnerabilità: soglia e scadenze",
  "settings.gatevista.modificaVuln": "Modifica le scadenze",
  "settings.gatevista.approva": "Chi approva gli override",
  "settings.gatevista.carico": "Carico…",
  "settings.gatevista.nonVisibile": "Non hai il permesso di vedere questa parte: ne risponde chi la configura.",
  "settings.gatevista.nessunAmbiente": "Nessun ambiente ha ancora regole: il gate lascia passare tutto.",
  "settings.gatevista.senzaRegole": "{env} non ha regole proprie: valgono quelle di «Tutti gli altri», se ci sono.",
  "settings.gatevista.modoGate": "come si comporta il gate",
  "settings.gatevista.proposta": "Proposta di partenza: non vale finché la politica della pipeline non viene salvata.",
  "settings.gatevista.nessuno": "nessuno",
  "settings.gatevista.nessunaScadenza": "nessuna scadenza",
  "settings.gatevista.giorni": { one: "{count} giorno", other: "{count} giorni" },
  "settings.gatevista.giorniDa": "da {a} a {b} giorni",
  "settings.gatevista.scadenzeDefault":
    "Scadenze per chiudere le CVE (valori di partenza, mai personalizzati) a seconda della criticità dell'applicazione:",
  "settings.gatevista.scadenze": "Scadenze per chiudere le CVE, a seconda della criticità dell'applicazione:",
  "settings.gatevista.sev.critical": "critica",
  "settings.gatevista.sev.high": "alta",
  "settings.gatevista.sev.medium": "media",
  "settings.gatevista.sev.low": "bassa",
  "settings.gatevista.overrideNo": "Su questo ambiente gli override sono spenti: un blocco non si supera.",
  "settings.gatevista.approvano": "Approvano, in sequenza: {nomi}.",
  "settings.gatevista.nessunApprovatore":
    "Nessuno è indicato: finché non scegli chi approva, nessun override si può chiedere.",
  "settings.gatevista.durata": {
    one: "Un override dura al massimo {count} ora.",
    other: "Un override dura al massimo {count} ore.",
  },

  "settings.gatevers.titolo": "Versioni delle regole",
  "settings.gatevers.vuoto": "Nessuna versione precedente: le regole non sono mai state cambiate.",
  "settings.gatevers.tolta": "regole tolte da {who} il {when}",
  "settings.gatevers.override": "override: {stato}",
  "settings.gatevers.tornaQuesta": "Torna a questa",
  "settings.gatevers.produzione": "produzione",
  "settings.gatevers.overrideOn": "consentiti, al massimo {count} ore",
  "settings.gatevers.overrideOff": "non consentiti",
  "settings.gatevers.modoRiga": "modalità «{mode}»",
  "settings.gatevers.nessunaRegola": "nessuna regola",
  "settings.gatevers.tocca": {
    zero: "Non tocca nessuna applicazione con installazioni in esercizio.",
    one: "Tocca {count} applicazione con installazioni in esercizio.",
    other: "Tocca {count} applicazioni con installazioni in esercizio.",
  },
  "settings.gatevers.toccaJolly": {
    zero: "Vale per gli ambienti senza regole proprie: oggi nessuna applicazione.",
    one: "Vale per gli ambienti senza regole proprie: oggi {count} applicazione.",
    other: "Vale per gli ambienti senza regole proprie: oggi {count} applicazioni.",
  },
} satisfies Source;
