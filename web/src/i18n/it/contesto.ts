// Cosa è stato rilasciato (pagina di un rilascio), filtro per applicazione dell'elenco dei
// rilasci, pipeline di un servizio e contesto dell'applicazione.
import type { Source } from "../types";

export default {
  // --- Pagina di un rilascio: «Cosa è stato rilasciato» ---
  "contesto.rilascio.titolo": "Cosa è stato rilasciato",
  "contesto.rilascio.aiuto":
    "Tutto ciò che è cambiato fra il rilascio precedente di questo servizio nello stesso ambiente e questo, anche se i commit non citano elementi di Regia.",
  "contesto.rilascio.commit.titolo": "Commit",
  "contesto.rilascio.commit.conteggio": { one: "{count} commit", other: "{count} commit" },
  "contesto.rilascio.commit.nessuno": "Nessun commit fra il rilascio {precedente} e questo.",
  "contesto.rilascio.commit.nessuno_primo": "Nessun commit letto fino a questo rilascio.",
  "contesto.rilascio.commit.no_log":
    "Regia non ha ancora letto i commit di questo servizio: dopo una sincronizzazione completa del repository compariranno qui.",
  "contesto.rilascio.commit.parziale":
    "L'elenco può essere incompleto: Regia legge i commit dalla prima sincronizzazione (al massimo gli ultimi 90 giorni) e il rilascio precedente è più vecchio, oppure non c'è.",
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
  "contesto.rilascio.cve.no_previous":
    "Primo rilascio osservato di questo servizio nell'ambiente: nessun rilascio precedente con cui confrontare le vulnerabilità.",
  "contesto.rilascio.cve.no_previous_scan": "Nessuna analisi della versione precedente: confronto non disponibile.",
  "contesto.rilascio.cve.no_current_scan": "Nessuna analisi di questa versione: confronto non disponibile.",
  "contesto.rilascio.sbom.titolo": "Pacchetti rispetto alla {precedente}",
  "contesto.rilascio.sbom.titolo_senza": "Pacchetti rispetto al rilascio precedente",
  "contesto.rilascio.sbom.riepilogo": "{aggiunti} aggiunti, {tolti} tolti, {cambiati} con la versione cambiata.",
  "contesto.rilascio.sbom.aggiunti": "Aggiunti",
  "contesto.rilascio.sbom.tolti": "Tolti",
  "contesto.rilascio.sbom.cambiati": "Versione cambiata",
  "contesto.rilascio.sbom.altri": "…e altri {n} non mostrati.",
  "contesto.rilascio.sbom.no_previous":
    "Primo rilascio osservato di questo servizio nell'ambiente: nessuna SBOM precedente con cui confrontare i pacchetti.",
  "contesto.rilascio.sbom.no_previous_sbom": "Nessuna SBOM della versione precedente: confronto non disponibile.",
  "contesto.rilascio.sbom.no_current_sbom": "Nessuna SBOM di questa versione: confronto non disponibile.",

  // --- Elenco dei rilasci: filtro per applicazione ---
  "contesto.filtro.applicazione": "Applicazione",
  "contesto.filtro.tutte": "Tutte le applicazioni",

  // --- Pipeline dei servizi (scheda produzione dell'applicazione) ---
  "contesto.pipeline.titolo": "Pipeline dei servizi",
  "contesto.pipeline.aiuto":
    "Per ogni servizio i workflow del repository, cosa li avvia e quali job eseguono, e gli ultimi esiti dei controlli che le pipeline hanno riportato a Regia.",
  "contesto.pipeline.workflow": "Workflow",
  "contesto.pipeline.esiti": "Ultimi esiti dei controlli",
  "contesto.pipeline.si_avvia": "Si avvia con:",
  "contesto.pipeline.job": "Job:",
  "contesto.pipeline.senza_dettagli": "Workflow generato da GitHub, senza un file da leggere.",
  "contesto.pipeline.disattivato": "disattivato",
  "contesto.pipeline.non_leggibili": "Elenco dei workflow non leggibile con questo collegamento.",
  "contesto.pipeline.non_leggibili_permesso": "Al collegamento GitHub serve il permesso «Actions» in lettura.",
  "contesto.pipeline.non_leggibili_repo": "Il repository non è visibile al collegamento.",
  "contesto.pipeline.non_letti":
    "L'elenco dei workflow non è ancora stato letto: serve un collegamento GitHub attivo e una sincronizzazione.",
  "contesto.pipeline.nessun_workflow": "Nessun workflow nel repository.",
  "contesto.pipeline.nessun_esito": "Nessun controllo riportato dalle pipeline negli ultimi 90 giorni.",
  "contesto.pipeline.aderenza_rimando":
    "Le pipeline osservate si vedono servizio per servizio nella scheda «Servizi e rilasci» di ogni applicazione, sezione «Pipeline dei servizi».",

  // --- Contesto dell'applicazione (scheda dell'applicazione) ---
  "contesto.app.titolo": "Contesto",
  "contesto.app.aiuto":
    "Ciò che Regia già sa di questa applicazione, raccolto dai connettori e dalle pipeline: niente da compilare a mano.",
  "contesto.app.descrizione": "Descrizione",
  "contesto.app.senza_descrizione": "Nessuna descrizione.",
  "contesto.app.team": "Team proprietario",
  "contesto.app.senza_team": "Nessun team proprietario.",
  "contesto.app.criticita": "Criticità",
  "contesto.app.dati": "Dati",
  "contesto.app.repository": "Repository",
  "contesto.app.senza_repository":
    "Nessun repository collegato: collega l'applicazione a un repository dal connettore GitHub o Gitea.",
  "contesto.app.ramo": "ramo {ramo}",
  "contesto.app.archiviato": "archiviato",
  "contesto.app.privato": "privato",
  "contesto.app.senza_descrizione_repo": "Il repository non ha una descrizione.",
  "contesto.app.servizi": "Servizi",
  "contesto.app.senza_servizi": "Nessun servizio: arrivano dalle pipeline e dai connettori.",
  "contesto.app.ultimo_rilascio": "Ultimo rilascio",
  "contesto.app.senza_rilascio": "Nessun rilascio osservato.",
  "contesto.app.rilascio_valore": "{servizio} {versione} in {ambiente}, {quando}",
  "contesto.app.produzione": "In produzione",
  "contesto.app.senza_produzione": "Nessuna versione in produzione osservata.",
  "contesto.app.produzione_valore": "{servizio} {versione} in {ambiente} da {quando}",
  "contesto.app.vulnerabilita": "Vulnerabilità aperte",
  "contesto.app.vuln_critiche": { one: "{count} critica", other: "{count} critiche" },
  "contesto.app.vuln_alte": { one: "{count} alta", other: "{count} alte" },
  "contesto.app.vuln_nessuna": "Nessuna critica o alta aperta.",
  "contesto.app.vuln_vedi": "Vedi le vulnerabilità",
  "contesto.app.vedi_produzione": "Servizi e rilasci",
} satisfies Source;
