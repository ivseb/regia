// Matrice di tracciabilità del progetto (docs/test-management.md).
import type { Source } from "../types";

export default {
  "tracciabilita.tab": "Tracciabilità",
  "tracciabilita.title": "Matrice di tracciabilità",
  "tracciabilita.intro": "Per ogni epic, storia, bug e requisito del progetto: quali casi di test lo provano e come sono andati. Ciò che non ha casi sta in cima.",
  "tracciabilita.soloNonCoperti": "Solo ciò che non è coperto",
  "tracciabilita.soloDifetti": "Solo con difetti aperti",
  "tracciabilita.scarica": "Scarica CSV",
  "tracciabilita.totali": "{total} righe, {uncovered} senza casi di test, {defects} con difetti aperti.",
  "tracciabilita.vuota": "Nessuna riga: sotto il progetto non c'è ancora nessun epic, storia o requisito.",
  "tracciabilita.mostraTutte": "Mostra tutte ({count})",
  "tracciabilita.nonCoperto": "Non coperto da nessun caso",
  "tracciabilita.difetti": "Difetti aperti: {list}",
} satisfies Source;
