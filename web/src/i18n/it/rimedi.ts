// Il flusso di correzione delle vulnerabilità (pages/vulnerabilities/Rimedi.tsx, Advisory.tsx;
// internal/modules/devsecops/remedies.go): l'avviso, i rimedi raggruppati, la scheda d'impatto.
import type { Source } from "../types";

export default {
  "rimedi.avviso.leggi": "Leggi l'avviso",
  "rimedi.avviso.leggi_n": "Avviso {n}",
  "rimedi.avviso.senza_descrizione":
    "Lo scanner non ha riportato una descrizione: l'avviso originale dice di cosa si tratta.",

  // Il pulsante «Prepara la correzione» spento: perché e dove si sblocca.
  "rimedi.op.spento.none":
    "Azione non ancora approvata per questa applicazione: nessuna azione configurata per il suo servizio.",
  "rimedi.op.sblocca.prepara": "Vai in «Prepara le vulnerabilità»",
  "rimedi.op.sblocca.azioni": "Vai alle azioni consentite",
  // Raggruppare l'elenco «Da correggere» per rimedio (pages/vulnerabilities/Rimedi.tsx).
  // La stessa CVE su più pacchetti dello stesso servizio: una riga sola.
  "rimedi.stessa_cve": { one: "Stessa CVE in un altro pacchetto:", other: "Stessa CVE in altri {count} pacchetti:" },
  // Percorso della dipendenza (dal grafo dello SBOM) e scheda d'impatto di un aggiornamento.
  "rimedi.percorso.titolo": "Come arriva nel servizio",
  "rimedi.percorso.diretta": "Diretta: la dichiara il servizio.",
  "rimedi.percorso.transitiva": "Transitiva, portata da",
  "rimedi.percorso.no_sbom": "Percorso non disponibile: nessuno SBOM del servizio contiene questo pacchetto.",
  "rimedi.percorso.no_graph": "Percorso non disponibile: lo SBOM non riporta le dipendenze.",
  "rimedi.percorso.not_reachable":
    "Percorso non disponibile: dallo SBOM il pacchetto non risulta raggiungibile dal servizio.",
  "rimedi.percorso.serve":
    "Servirebbe che la pipeline inviasse lo SBOM con le dipendenze (CycloneDX «dependencies», SPDX «relationships»): gli SBOM già ricevuti non le contengono.",
  "rimedi.ambito.development":
    "Lo SBOM lo segna come dipendenza di sviluppo: potrebbe non finire nel prodotto. Verificalo.",
  "rimedi.ambito.excluded": "Lo SBOM lo segna come escluso dal prodotto. Verificalo.",
  "rimedi.ambito.optional": "Lo SBOM lo segna come opzionale: potrebbe non servire a runtime. Verificalo.",
} satisfies Source;
