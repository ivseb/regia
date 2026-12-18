// Requisiti veri dalle regole dei questionari (kind «requirement»). Vedi docs/development/requirements.md.
import type { Source } from "../types";

export default {
  "work.requirementsQ.proposed.titolo": "Requisiti proposti dalle risposte",
  "work.requirementsQ.proposed.guida":
    "Diventano requisiti veri quando la valutazione si chiude con esito favorevole o con prescrizioni; il team della valutazione li verifica.",
  "work.requirementsQ.proposed.nessuno": "Per ora nessuno: dipendono dalle risposte.",
  "work.requirementsQ.proposed.manuale": "Verifica manuale con firma",
  "work.requirementsQ.proposed.fromEvidence": "Verifica da evidenza ({check})",
} satisfies Source;
