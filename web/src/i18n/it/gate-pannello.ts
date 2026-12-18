// Gate di rilascio dove si lavora: pannello dell'applicazione, della richiesta e del change, prova per versione e
// istante, e pagina delle decisioni (pages/GatePanel.tsx, pages/DecisioniGate.tsx).
import type { Source } from "../types";

export default {
  "gate.pannello.introChange":
    "Per ogni versione collegata a questo change e per ogni ambiente con regole: che cosa risponderebbe {now} il gate, e che cosa ha risposto davvero alle ultime chiamate.",
  "gate.pannello.adesso": "adesso",
  "gate.pannello.nessunaVersione":
    "Nessuna versione è ancora collegata a questo change. Compare quando un rilascio pianificato o un deploy lo cita.",
  "gate.pannello.fonte.planned": "rilascio pianificato",
  "gate.pannello.fonte.plannedOn": "rilascio pianificato per il {date}",
  "gate.pannello.fonte.deployed": "in esercizio",
  "gate.pannello.fonte.last_decision": "ultima domanda della pipeline",
  "gate.pannello.fonte.change": "versione del change",
  "gate.pannello.versione": "versione {version}",
  "gate.pannello.senzaVersione": "senza versione",
  "gate.pannello.change": "change {number}",
  "gate.pannello.mostraMotivi": "Mostra i motivi",
  "gate.pannello.nonSo":
    "Non so quale versione valutare in {env}: nessun rilascio pianificato, nessun deploy e nessuna domanda della pipeline. Indica la versione e il change.",

  "gate.pannello.installataSenza":
    "Questa versione è già installata in {env}: non si valuta adesso. La pipeline non ha chiesto il gate prima di installarla, quindi non c'è una decisione registrata. Per un altro caso usa la prova qui sotto.",
  "gate.pannello.lead.pass": "Via libera.",
  "gate.pannello.lead.warn": "Via libera con avvisi.",
  "gate.pannello.lead.fail": "Bloccato.",
  "gate.pannello.lead.override": "Via libera con un override approvato.",
  "gate.pannello.resto.tutteOk": "Tutte le regole sono soddisfatte.",
  "gate.pannello.resto.avvisi": { one: "1 avviso: {first}", other: "{count} avvisi: {first}" },
  "gate.pannello.resto.nonSoddisfatte": {
    one: "1 regola non soddisfatta: {first}",
    other: "{count} regole non soddisfatte: {first}",
  },
  "gate.pannello.resto.soloAvviso": {
    one: "1 regola non soddisfatta, ma il gate di questo ambiente avvisa e non blocca: {first}",
    other: "{count} regole non soddisfatte, ma il gate di questo ambiente avvisa e non blocca: {first}",
  },
  "gate.pannello.resto.override": {
    one: "1 regola superata dall'override: {first}",
    other: "{count} regole superate dall'override: {first}",
  },

  "gate.prova.apri": "Prova con un'altra versione, data e ora",
  "gate.prova.chiudi": "Chiudi la prova",
  "gate.prova.titolo": "Prova per",
  "gate.prova.versione": "Versione",
  "gate.prova.change": "Change",
  "gate.prova.changeEsempio": "CHG-8",
  "gate.prova.quando": "Data e ora",
  "gate.prova.quandoAiuto": "Vuoto: adesso. La finestra di rilascio si valuta a quell'ora.",
  "gate.prova.vai": "Prova",
  "gate.prova.inCorso": "Provo…",
  "gate.prova.risultato": "Risultato per {version}, {when}",
  "gate.prova.versioneObbligatoria": "Indica la versione o il change.",
  "gate.prova.adesso": "adesso",
  "gate.prova.overridePendente": "C'è già un override in attesa di approvazione per questo ambiente.",

  "gate.decisioni.titolo": "Decisioni del gate",
  "gate.decisioni.intro":
    "Che cosa ha risposto il gate alla pipeline. In cima i blocchi ancora aperti, cioè le versioni la cui ultima risposta è «bloccato»; sotto tutte le altre, una riga per rilascio.",
  "gate.decisioni.bloccati": "Blocchi aperti",
  "gate.decisioni.nessunBlocco": "Nessun blocco aperto: l'ultima risposta del gate a ogni rilascio non è «bloccato».",
  "gate.decisioni.altre": "Altre decisioni",
  "gate.decisioni.nessuna": "La pipeline non ha ancora chiesto il gate.",
  "gate.decisioni.vaiPannello": "Decisioni del gate: blocchi aperti e storico",
  "gate.decisioni.tutte": "Tutte le decisioni del gate",
  "gate.decisioni.nota.arrivata":
    "La versione è arrivata lo stesso in {env}: la pipeline non ha atteso la risposta del gate.",
  "gate.decisioni.nota.avviso": "Il gate di {env} è in avviso: non blocca, la versione può uscire.",
  "gate.decisioni.nota.override": "Bloccata, poi superata con un override approvato.",
  "gate.decisioni.nota.poiPassata": "Bloccata, poi passata a una nuova domanda ({when}).",
  "gate.decisioni.conteggio": { one: "{count} blocco aperto", other: "{count} blocchi aperti" },
} satisfies Source;
