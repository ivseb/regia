// Importare i fogli Excel dei risultati di Checkmarx (pages/vulnerabilities/ImportResults.tsx).
import type { Source } from "../types";

export default {
  "findings.import.open": "Importa da Excel",
  "findings.import.title": "Importa i risultati di Checkmarx",
  "findings.import.files": "Fogli Excel",
  "findings.import.filesHint":
    "Puoi sceglierne più d'uno insieme: librerie, immagini, configurazioni e segreti. Prima di scrivere ti mostro che cosa c'è dentro.",
  "findings.import.branch": "ramo {branch}",
  "findings.import.scanned": "analisi del {date}",
  "findings.import.version": "versione {version}",
  "findings.import.critical": { one: "{count} critico", other: "{count} critici" },
  "findings.import.high": { one: "{count} alto", other: "{count} alti" },
  "findings.import.goesTo": "Va in {application}, parte {service}",
  "findings.import.newPart": "Regia non la conosce ancora. Nome della parte nuova",
  "findings.import.cannotCreate": "Regia non la conosce ancora: la collega chi configura DevSecOps.",
  "findings.import.application": "Applicazione delle parti nuove",
  "findings.import.replaces":
    "Per ogni progetto il foglio nuovo prende il posto di quello importato prima: ciò che non c'è più risulta corretto. I progetti che non sono nel foglio restano come sono.",
  "findings.import.save": { one: "Importa {count} progetto", other: "Importa {count} progetti" },
  "findings.import.done": {
    one: "Importato {count} problema. Lo trovi in questo elenco e nelle Azioni.",
    other: "Importati {count} problemi. Li trovi in questo elenco e nelle Azioni.",
  },
  "findings.import.already": "Questi fogli erano già stati importati: non è cambiato niente.",
  "findings.import.problem.unknown_sheet": {
    one: "Il foglio «{sheet}» non ha risultati che riconosco: lo salto.",
    other: "Il foglio «{sheet}» non ha risultati che riconosco: lo salto.",
  },
  "findings.import.problem.skipped_rows": {
    one: "Nel foglio «{sheet}» {count} riga non dice progetto, gravità o problema: la salto.",
    other: "Nel foglio «{sheet}» {count} righe non dicono progetto, gravità o problema: le salto.",
  },
} satisfies Source;
