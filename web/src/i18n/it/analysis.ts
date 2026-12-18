// Testi dei gruppi di chiavi «analysis.pendingHelp.», «analysis.chooseAction.», «analysis.fromHint.», «analysis.fromRequest.», «analysis.variant.», «analysis.whyEdit.», «analysis.seeMap.», «analysis.mismatch.» e altre.
import type { Source } from "../types";

export default {
  "analysis.pendingHelp":
    "Per completare l’analisi apri ogni area da valutare e scegli “Aggiorna l’analisi”. Indica se serve un intervento, se basta una verifica o se l’area va esclusa. Stima solo gli interventi.",
  "analysis.chooseAction": "Apri per decidere",
  "analysis.fromHint":
    "Include le applicazioni attive nell’analisi, anche quelle da verificare. Il collegamento alla richiesta è automatico.",
  "analysis.fromRequest": "Crea diagramma dalle aree coinvolte",
  "analysis.variant": "Proposta",
  "analysis.whyEdit": "Nessun WP. Indica il motivo o cosa deve essere verificato.",
  "analysis.seeMap": "Esplora dipendenze",
  "analysis.mismatch": "Stima diversa sul WP. Controlla il piano e il costo ereditato prima di confermare.",
  "analysis.legacy": "WP già aperto · riesamina il perimetro con il PM",
  "analysis.outside":
    "Fuori dal piano. Prima di escludere un intervento rivedi le dipendenze. Il salvataggio toglie stime e date operative.",
  "analysis.checks": "Apri requisiti e verifiche",
  "analysis.why": "Motivo o verifica richiesta",
  "analysis.decide": "Valutazioni e verifiche restano nella richiesta. Solo gli interventi generano work package.",
  "analysis.verify": "Solo verifica",
  "analysis.pending": "Da valutare",
  "analysis.none": "Escluso dal piano · nessun intervento",
  "analysis.change.application": "Applicazione",
  "analysis.change.changeKind": "Tipo di modifica",

  // Richiesta: gli impatti nel tempo (il piano del lavoro è quello del progetto).
  "analysis.plan.tab": "Impatti nel tempo",
  "analysis.plan.path": "demand / {key} / impatti nel tempo",
  "analysis.plan.analysisLink": "Impatti nel tempo",
} satisfies Source;
