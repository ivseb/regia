// Il flusso di correzione delle vulnerabilità (pages/vulnerabilities/Rimedi.tsx, Advisory.tsx;
// internal/modules/devsecops/remedies.go): l'avviso, i rimedi raggruppati, la scheda d'impatto.
import type { Source } from "../types";

export default {
  "remedies.avviso.leggi": "Leggi l'avviso",
  "remedies.avviso.leggi_n": "Avviso {n}",
  "remedies.avviso.senza_descrizione":
    "Lo scanner non ha riportato una descrizione: l'avviso originale dice di cosa si tratta.",

  // Il pulsante «Prepara la correzione» spento: perché e dove si sblocca.
  "remedies.op.spento.none":
    "Azione non ancora approvata per questa applicazione: nessuna azione configurata per il suo servizio.",
  "remedies.op.sblocca.prepara": "Vai in «Prepara le vulnerabilità»",
  "remedies.op.sblocca.azioni": "Vai alle azioni consentite",
  // Raggruppare l'elenco «Da correggere» per rimedio (pages/vulnerabilities/Rimedi.tsx).
  // La stessa CVE su più pacchetti dello stesso servizio: una riga sola.
  "remedies.stessa_cve": { one: "Stessa CVE in un altro pacchetto:", other: "Stessa CVE in altri {count} pacchetti:" },
  // Percorso della dipendenza (dal grafo dello SBOM) e scheda d'impatto di un aggiornamento.
  "remedies.percorso.titolo": "Come arriva nel servizio",
  "remedies.percorso.diretta": "Diretta: la dichiara il servizio.",
  "remedies.percorso.transitiva": "Transitiva, portata da",
  "remedies.percorso.no_sbom": "Percorso non disponibile: nessuno SBOM del servizio contiene questo pacchetto.",
  "remedies.percorso.no_graph": "Percorso non disponibile: lo SBOM non riporta le dipendenze.",
  "remedies.percorso.not_reachable":
    "Percorso non disponibile: dallo SBOM il pacchetto non risulta raggiungibile dal servizio.",
  "remedies.percorso.serve":
    "Servirebbe che la pipeline inviasse lo SBOM con le dipendenze (CycloneDX «dependencies», SPDX «relationships»): gli SBOM già ricevuti non le contengono.",
  "remedies.ambito.development":
    "Lo SBOM lo segna come dipendenza di sviluppo: potrebbe non finire nel prodotto. Verificalo.",
  "remedies.ambito.excluded": "Lo SBOM lo segna come escluso dal prodotto. Verificalo.",
  "remedies.ambito.optional": "Lo SBOM lo segna come opzionale: potrebbe non servire a runtime. Verificalo.",
} satisfies Source;
