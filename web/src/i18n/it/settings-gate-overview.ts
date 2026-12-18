import type { Source } from "../types";

// Configurazione del gate: la vista d'insieme «che cosa controlla», le versioni delle regole e
// l'impatto di una modifica.
export default {
  "settings.gatevista.titolo": "Gate di produzione: che cosa controlla",
  "settings.gatevista.intro":
    "Ciò che decide se un rilascio passa, in un posto solo. Si legge qui; per cambiare una parte si apre la sua pagina.",
  "settings.gatevista.regole": "Regole del gate · {env}",
  "settings.gatevista.editHere": "Modifica qui sotto",
  "settings.gatevista.pipeline": "Controlli della pipeline, per classe di applicazione",
  "settings.gatevista.editPipeline": "Modifica la politica della pipeline",
  "settings.gatevista.vulnerabilita": "Vulnerabilità: soglia e scadenze",
  "settings.gatevista.editVuln": "Modifica le scadenze",
  "settings.gatevista.approva": "Chi approva gli override",
  "settings.gatevista.carico": "Carico…",
  "settings.gatevista.notVisible": "Non hai il permesso di vedere questa parte: ne risponde chi la configura.",
  "settings.gatevista.noEnvironment": "Nessun ambiente ha ancora regole: il gate lascia passare tutto.",
  "settings.gatevista.noRules": "{env} non ha regole proprie: valgono quelle di «Tutti gli altri», se ci sono.",
  "settings.gatevista.gateMode": "come si comporta il gate",
  "settings.gatevista.proposta": "Proposta di partenza: non vale finché la politica della pipeline non viene salvata.",
  "settings.gatevista.nessuno": "nessuno",
  "settings.gatevista.noDeadline": "nessuna scadenza",
  "settings.gatevista.giorni": { one: "{count} giorno", other: "{count} giorni" },
  "settings.gatevista.daysFrom": "da {a} a {b} giorni",
  "settings.gatevista.defaultDeadlines":
    "Scadenze per chiudere le CVE (valori di partenza, mai personalizzati) a seconda della criticità dell'applicazione:",
  "settings.gatevista.scadenze": "Scadenze per chiudere le CVE, a seconda della criticità dell'applicazione:",
  "settings.gatevista.sev.critical": "critica",
  "settings.gatevista.sev.high": "alta",
  "settings.gatevista.sev.medium": "media",
  "settings.gatevista.sev.low": "bassa",
  "settings.gatevista.overrideNo": "Su questo ambiente gli override sono spenti: un blocco non si supera.",
  "settings.gatevista.approve_pl": "Approvano, in sequenza: {nomi}.",
  "settings.gatevista.noApprover":
    "Nessuno è indicato: finché non scegli chi approva, nessun override si può chiedere.",
  "settings.gatevista.durata": {
    one: "Un override dura al massimo {count} ora.",
    other: "Un override dura al massimo {count} ore.",
  },

  "settings.gatevers.titolo": "Versioni delle regole",
  "settings.gatevers.vuoto": "Nessuna versione precedente: le regole non sono mai state cambiate.",
  "settings.gatevers.tolta": "regole tolte da {who} il {when}",
  "settings.gatevers.override": "override: {stato}",
  "settings.gatevers.backToThis": "Torna a questa",
  "settings.gatevers.produzione": "produzione",
  "settings.gatevers.overrideOn": "consentiti, al massimo {count} ore",
  "settings.gatevers.overrideOff": "non consentiti",
  "settings.gatevers.modeRow": "modalità «{mode}»",
  "settings.gatevers.noRule": "nessuna regola",
  "settings.gatevers.touches": {
    zero: "Non tocca nessuna applicazione con installazioni in esercizio.",
    one: "Tocca {count} applicazione con installazioni in esercizio.",
    other: "Tocca {count} applicazioni con installazioni in esercizio.",
  },
  "settings.gatevers.touchesWildcard": {
    zero: "Vale per gli ambienti senza regole proprie: oggi nessuna applicazione.",
    one: "Vale per gli ambienti senza regole proprie: oggi {count} applicazione.",
    other: "Vale per gli ambienti senza regole proprie: oggi {count} applicazioni.",
  },
} satisfies Source;
