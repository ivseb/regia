// Cosa è stato rilasciato (pagina di un rilascio), filtro per applicazione dell'elenco dei
// rilasci, pipeline di un servizio e contesto dell'applicazione.
import type { Source } from "../types";

export default {
  // --- Pagina di un rilascio: «Cosa è stato rilasciato» ---
  "contesto.rilascio.titolo": "Cosa è stato rilasciato",
  "contesto.rilascio.aiuto": "Tutto ciò che è cambiato fra il rilascio precedente di questo servizio nello stesso ambiente e questo, anche se i commit non citano elementi di Regia.",
  "contesto.rilascio.commit.titolo": "Commit",
  "contesto.rilascio.commit.conteggio": { one: "{count} commit", other: "{count} commit" },
  "contesto.rilascio.commit.nessuno": "Nessun commit fra il rilascio {precedente} e questo.",
  "contesto.rilascio.commit.nessuno_primo": "Nessun commit letto fino a questo rilascio.",
  "contesto.rilascio.commit.no_log": "Regia non ha ancora letto i commit di questo servizio: dopo una sincronizzazione completa del repository compariranno qui.",
  "contesto.rilascio.commit.parziale": "L'elenco può essere incompleto: Regia legge i commit dalla prima sincronizzazione (al massimo gli ultimi 90 giorni) e il rilascio precedente è più vecchio, oppure non c'è.",
  "contesto.rilascio.commit.troncato": "Mostrati i più recenti {mostrati} di {totale}.",
  "contesto.rilascio.commit.apri": "Apri il commit {sha}",
  "contesto.rilascio.cve.titolo": "Vulnerabilità rispetto alla {precedente}",
  "contesto.rilascio.cve.titolo_senza": "Vulnerabilità rispetto al rilascio precedente",
  "contesto.rilascio.cve.riepilogo": "{introdotte} introdotte, {chiuse} chiuse, {invariate} invariate.",
  "contesto.rilascio.cve.introdotte": "Introdotte",
  "contesto.rilascio.cve.chiuse": "Chiuse",
  "contesto.rilascio.cve.nessuna": "Nessuna",
  "contesto.rilascio.cve.altre": "…e altre {n} non mostrate.",
  "contesto.rilascio.cve.correzione": "correggibile con {versione}",
  "contesto.rilascio.cve.no_previous": "Primo rilascio osservato di questo servizio nell'ambiente: nessun rilascio precedente con cui confrontare le vulnerabilità.",
  "contesto.rilascio.cve.no_previous_scan": "Nessuna analisi della versione precedente: confronto non disponibile.",
  "contesto.rilascio.cve.no_current_scan": "Nessuna analisi di questa versione: confronto non disponibile.",
  "contesto.rilascio.sbom.titolo": "Pacchetti rispetto alla {precedente}",
  "contesto.rilascio.sbom.titolo_senza": "Pacchetti rispetto al rilascio precedente",
  "contesto.rilascio.sbom.riepilogo": "{aggiunti} aggiunti, {tolti} tolti, {cambiati} con la versione cambiata.",
  "contesto.rilascio.sbom.aggiunti": "Aggiunti",
  "contesto.rilascio.sbom.tolti": "Tolti",
  "contesto.rilascio.sbom.cambiati": "Versione cambiata",
  "contesto.rilascio.sbom.altri": "…e altri {n} non mostrati.",
  "contesto.rilascio.sbom.no_previous": "Primo rilascio osservato di questo servizio nell'ambiente: nessuna SBOM precedente con cui confrontare i pacchetti.",
  "contesto.rilascio.sbom.no_previous_sbom": "Nessuna SBOM della versione precedente: confronto non disponibile.",
  "contesto.rilascio.sbom.no_current_sbom": "Nessuna SBOM di questa versione: confronto non disponibile.",

  // --- Elenco dei rilasci: filtro per applicazione ---
  "contesto.filtro.applicazione": "Applicazione",
  "contesto.filtro.tutte": "Tutte le applicazioni",
} satisfies Source;
