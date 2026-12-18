// Matrice di tracciabilità del progetto (docs/test-management.md).
import type { Source } from "../types";

export default {
  "traceability.origine": "Origine",
  "traceability.progetto": "Progetto",
  "traceability.richiesta": "Richiesta",
  "traceability.totale": "{n} requisiti nelle origini visibili",
  "traceability.ambito": "Filtri, modifiche ed esportazione si applicano all’origine selezionata.",
  "traceability.unavailable": "Conteggi parziali. Seleziona l’origine per i dettagli.",
  "traceability.metodo.manual": "Verifica manuale",
  "traceability.metodo.evidence": "Evidenza automatica",
  "traceability.metodo.pentest": "Penetration test",
  "traceability.metodo.audit": "Audit",
  "traceability.senza": "Nessun caso associato",
  "traceability.parziale": "Matrice parziale. I conteggi e il CSV riguardano solo le righe caricate.",
  "traceability.cerca": "Filtra per chiave, titolo o origine",
  "traceability.intero": "Scarica CSV completo",
  "traceability.tipi": "{req} requisiti · {work} elementi di lavoro",
  "traceability.tab": "Tracciabilità",
  "traceability.title": "Matrice di tracciabilità",
  "traceability.intro":
    "Include le richieste collegate e il lavoro delle aree. L’assenza di un caso di test non indica da sola una verifica mancante. Controlla il metodo previsto per ogni requisito.",
  "traceability.onlyUncovered": "Solo senza casi di test",
  "traceability.onlyDefects": "Solo con difetti aperti",
  "traceability.download": "Scarica CSV",
  "traceability.totals": "{total} righe, {uncovered} senza casi di test, {defects} con difetti aperti.",
  "traceability.vuota": "Nessun elemento corrisponde ai filtri.",
  "traceability.showAllF": "Mostra tutte ({count})",
  "traceability.notCovered": "Non coperto da nessun caso",
  "traceability.defects": "Difetti aperti: {list}",
} satisfies Source;
