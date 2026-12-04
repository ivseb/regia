// Il flusso di correzione delle vulnerabilità (pages/vulnerabilita/Rimedi.tsx, Avviso.tsx;
// internal/modules/devsecops/remedies.go): l'avviso, i rimedi raggruppati, la scheda d'impatto.
import type { Source } from "../types";

export default {
  "rimedi.avviso.leggi": "Leggi l'avviso",
  "rimedi.avviso.leggi_n": "Avviso {n}",
  "rimedi.avviso.senza_descrizione": "Lo scanner non ha riportato una descrizione: l'avviso originale dice di cosa si tratta.",

  // Il pulsante «Prepara la correzione» spento: perché e dove si sblocca.
  "rimedi.op.spento.none": "Azione non ancora approvata per questa applicazione: nessuna azione configurata per il suo servizio.",
  "rimedi.op.sblocca.prepara": "Vai in «Prepara le vulnerabilità»",
  "rimedi.op.sblocca.azioni": "Vai alle azioni consentite",
} satisfies Source;
