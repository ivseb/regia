// Analisi all'invio della richiesta: categoria di rischio e applicazioni impattate proposte dopo
// l'invio (internal/ai/submit.go). Le chiavi iniziano con «ai.»: vedi docs/development/texts-and-languages.md.
import type { Source } from "../types";

export default {
  "ai.cfg.submitTitle": "Analisi all'invio delle richieste",
  "ai.cfg.submit": "Analizza ogni richiesta appena inviata",
  "ai.cfg.submitHelp":
    "Dopo l'invio (dal portale o dall'interno) Regia propone in background la categoria di rischio, fra i valori del campo a elenco «categoria_rischio» della richiesta, e le applicazioni impattate. Ogni richiesta costa una chiamata rapida e una approfondita; un errore dell'AI non ferma l'invio. Decide chi fa l'analisi della richiesta, mai il richiedente.",
  "ai.intake.title": "Analisi all'invio",
  "ai.intake.running": "Regia sta analizzando la richiesta appena inviata…",
  "ai.intake.riskLabel": "Proposta per {field}",
  "ai.intake.accept": "Accetta",
  "ai.intake.discard": "Scarta",
  "ai.intake.acceptRisk": "Accetta {value} come {field}",
  "ai.intake.discardRisk": "Scarta {value} come {field}",
  "ai.intake.accepted": "Accettata: il valore è nel campo della richiesta.",
  "ai.intake.discarded": "Scartata.",
  "ai.intake.current": "Valore attuale: {value}.",
  "ai.intake.riskNone": "Nessuna categoria di rischio adatta fra quelle configurate.",
  "ai.intake.riskNoField":
    "Nessuna categoria di rischio proposta: la richiesta non ha il campo a elenco «categoria_rischio».",
  "ai.intake.riskSet": "La categoria di rischio era già indicata nella richiesta.",
  "ai.intake.riskError": "Categoria di rischio non proposta: {reason}.",
  "ai.intake.impacts": {
    one: "Un'applicazione proposta all'invio da decidere: la trovi negli impatti proposti qui sotto.",
    other: "{count} applicazioni proposte all'invio da decidere: le trovi negli impatti proposti qui sotto.",
  },
  "ai.intake.impactsNone": "Nessuna applicazione da proporre all'invio.",
  "ai.intake.impactsDecided": "Le applicazioni proposte all'invio sono già state decise.",
  "ai.intake.impactsOff": "Impatti non proposti: il modulo Architettura è spento.",
  "ai.intake.impactsError": "Impatti non proposti: {reason}.",
  "ai.intake.reason.budget": "budget dell'AI esaurito",
  "ai.intake.reason.model": "manca il modello della funzione",
  "ai.intake.reason.other": "errore del fornitore ({code})",
  "ai.intake.goImpacts": "Vai agli impatti proposti",
  "ai.intake.badge": "All'invio",
  "ai.intake.badgeTitle": "Proposta dall'analisi all'invio della richiesta",
  "ai.triage.risk": "Categoria di rischio proposta",
  "ai.triage.discard": "Scarta",
  "ai.triage.discardField": "Scarta {name}: {value}",
  "ai.triage.discarded": "Scartata",
  "ai.triage.afterSave":
    "Dopo il salvataggio Regia propone anche le applicazioni impattate: chi fa l'analisi le trova nella scheda Analisi della richiesta.",
} satisfies Source;
