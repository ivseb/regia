// Matrice di tracciabilità del progetto (docs/test-management.md).
import type { Source } from "../types";

export default {
  "tracciabilita.origine": "Origine",
  "tracciabilita.progetto": "Progetto",
  "tracciabilita.richiesta": "Richiesta",
  "tracciabilita.totale": "{n} requisiti nelle origini visibili",
  "tracciabilita.ambito": "Filtri, modifiche ed esportazione si applicano all’origine selezionata.",
  "tracciabilita.nonDisponibile": "Conteggi parziali. Seleziona l’origine per i dettagli.",
  "tracciabilita.metodo.manual": "Verifica manuale",
  "tracciabilita.metodo.evidence": "Evidenza automatica",
  "tracciabilita.metodo.pentest": "Penetration test",
  "tracciabilita.metodo.audit": "Audit",
  "tracciabilita.senza": "Nessun caso associato",
  "tracciabilita.parziale": "Matrice parziale. I conteggi e il CSV riguardano solo le righe caricate.",
  "tracciabilita.cerca": "Filtra per chiave, titolo o origine",
  "tracciabilita.intero": "Scarica CSV completo",
  "tracciabilita.tipi": "{req} requisiti · {work} elementi di lavoro",
  "tracciabilita.tab": "Tracciabilità",
  "tracciabilita.title": "Matrice di tracciabilità",
  "tracciabilita.intro":
    "Include le richieste collegate e il lavoro delle aree. L’assenza di un caso di test non indica da sola una verifica mancante. Controlla il metodo previsto per ogni requisito.",
  "tracciabilita.soloNonCoperti": "Solo senza casi di test",
  "tracciabilita.soloDifetti": "Solo con difetti aperti",
  "tracciabilita.scarica": "Scarica CSV",
  "tracciabilita.totali": "{total} righe, {uncovered} senza casi di test, {defects} con difetti aperti.",
  "tracciabilita.vuota": "Nessun elemento corrisponde ai filtri.",
  "tracciabilita.mostraTutte": "Mostra tutte ({count})",
  "tracciabilita.nonCoperto": "Non coperto da nessun caso",
  "tracciabilita.difetti": "Difetti aperti: {list}",
} satisfies Source;
