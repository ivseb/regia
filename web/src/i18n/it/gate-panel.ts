// Gate di rilascio dove si lavora: pannello dell'applicazione, della richiesta e del change, prova per versione e
// istante, e pagina delle decisioni (pages/devsecops/GatePanel.tsx, pages/devsecops/GateDecisions.tsx).
import type { Source } from "../types";

export default {
  "gate.panel.introChange":
    "Per ogni versione collegata a questo change e per ogni ambiente con regole: che cosa risponderebbe {now} il gate, e che cosa ha risposto davvero alle ultime chiamate.",
  "gate.panel.now": "adesso",
  "gate.panel.nessunaVersione":
    "Nessuna versione è ancora collegata a questo change. Compare quando un rilascio pianificato o un deploy lo cita.",
  "gate.panel.fonte.planned": "rilascio pianificato",
  "gate.panel.fonte.plannedOn": "rilascio pianificato per il {date}",
  "gate.panel.fonte.deployed": "in esercizio",
  "gate.panel.fonte.last_decision": "ultima domanda della pipeline",
  "gate.panel.fonte.change": "versione del change",
  "gate.panel.versione": "versione {version}",
  "gate.panel.senzaVersione": "senza versione",
  "gate.panel.change": "change {number}",
  "gate.panel.showReasons": "Mostra i motivi",
  "gate.panel.nonSo":
    "Non so quale versione valutare in {env}: nessun rilascio pianificato, nessun deploy e nessuna domanda della pipeline. Indica la versione e il change.",

  "gate.panel.installedWithout":
    "Questa versione è già installata in {env}: non si valuta adesso. La pipeline non ha chiesto il gate prima di installarla, quindi non c'è una decisione registrata. Per un altro caso usa la prova qui sotto.",
  "gate.panel.lead.pass": "Via libera.",
  "gate.panel.lead.warn": "Via libera con avvisi.",
  "gate.panel.lead.fail": "Bloccato.",
  "gate.panel.lead.override": "Via libera con un override approvato.",
  "gate.panel.resto.allOk": "Tutte le regole sono soddisfatte.",
  "gate.panel.resto.avvisi": { one: "1 avviso: {first}", other: "{count} avvisi: {first}" },
  "gate.panel.resto.unmet": {
    one: "1 regola non soddisfatta: {first}",
    other: "{count} regole non soddisfatte: {first}",
  },
  "gate.panel.resto.warningOnly": {
    one: "1 regola non soddisfatta, ma il gate di questo ambiente avvisa e non blocca: {first}",
    other: "{count} regole non soddisfatte, ma il gate di questo ambiente avvisa e non blocca: {first}",
  },
  "gate.panel.resto.override": {
    one: "1 regola superata dall'override: {first}",
    other: "{count} regole superate dall'override: {first}",
  },

  "gate.prova.open": "Prova con un'altra versione, data e ora",
  "gate.prova.close": "Chiudi la prova",
  "gate.prova.titolo": "Prova per",
  "gate.prova.versione": "Versione",
  "gate.prova.change": "Change",
  "gate.prova.changeExample": "CHG-8",
  "gate.prova.quando": "Data e ora",
  "gate.prova.whenHelp": "Vuoto: adesso. La finestra di rilascio si valuta a quell'ora.",
  "gate.prova.vai": "Prova",
  "gate.prova.inProgress": "Provo…",
  "gate.prova.result": "Risultato per {version}, {when}",
  "gate.prova.versionRequired": "Indica la versione o il change.",
  "gate.prova.now": "adesso",
  "gate.prova.overridePending": "C'è già un override in attesa di approvazione per questo ambiente.",

  "gate.decisioni.titolo": "Decisioni del gate",
  "gate.decisioni.intro":
    "Che cosa ha risposto il gate alla pipeline. In cima i blocchi ancora aperti, cioè le versioni la cui ultima risposta è «bloccato»; sotto tutte le altre, una riga per rilascio.",
  "gate.decisioni.blocked_pl": "Blocchi aperti",
  "gate.decisioni.noBlock": "Nessun blocco aperto: l'ultima risposta del gate a ogni rilascio non è «bloccato».",
  "gate.decisioni.altre": "Altre decisioni",
  "gate.decisioni.search": "Cerca applicazione, servizio, versione o change",
  "gate.decisioni.noMatch": "Nessuna decisione con queste parole.",
  "gate.reason.detail": "Quali sono",
  "gate.reason.others": "Dicono no anche: {names}.",
  "gate.reason.warns": "Avvisano soltanto: {names}.",
  "gate.reason.asked": "Chiesto da {who}, {when}",
  "gate.decisioni.nessuna": "La pipeline non ha ancora chiesto il gate.",
  "gate.decisioni.goToPanel": "Decisioni del gate: blocchi aperti e storico",
  "gate.decisioni.tutte": "Tutte le decisioni del gate",
  "gate.decisioni.nota.arrived":
    "La versione è arrivata lo stesso in {env}: la pipeline non ha atteso la risposta del gate.",
  "gate.decisioni.nota.avviso": "Il gate di {env} è in avviso: non blocca, la versione può uscire.",
  "gate.decisioni.nota.override": "Bloccata, poi superata con un override approvato.",
  "gate.decisioni.nota.thenPassed": "Bloccata, poi passata a una nuova domanda ({when}).",
  "gate.decisioni.count": { one: "{count} blocco aperto", other: "{count} blocchi aperti" },
} satisfies Source;
