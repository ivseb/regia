// Requisiti veri dalle regole dei questionari (kind «requirement»). Vedi docs/sviluppo/requisiti.md.
import type { Source } from "../types";

export default {
  "work.requisitiQ.proposti.titolo": "Requisiti proposti dalle risposte",
  "work.requisitiQ.proposti.guida":
    "Diventano requisiti veri quando la valutazione si chiude con esito favorevole o con prescrizioni; il team della valutazione li verifica.",
  "work.requisitiQ.proposti.nessuno": "Per ora nessuno: dipendono dalle risposte.",
  "work.requisitiQ.proposti.manuale": "Verifica manuale con firma",
  "work.requisitiQ.proposti.daEvidenza": "Verifica da evidenza ({check})",
} satisfies Source;
