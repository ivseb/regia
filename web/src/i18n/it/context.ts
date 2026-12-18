// Cosa è stato rilasciato (pagina di un rilascio), filtro per applicazione dell'elenco dei
// rilasci, pipeline di un servizio e contesto dell'applicazione.
import type { Source } from "../types";

export default {
  // --- Pagina di un rilascio: «Cosa è stato rilasciato» ---
  "context.rilascio.titolo": "Cosa è stato rilasciato",
  "context.rilascio.aiuto":
    "Tutto ciò che è cambiato fra il rilascio precedente di questo servizio nello stesso ambiente e questo, anche se i commit non citano elementi di Regia.",
  "context.rilascio.commit.titolo": "Commit",
  "context.rilascio.commit.conteggio": { one: "{count} commit", other: "{count} commit" },
  "context.rilascio.commit.nessuno": "Nessun commit fra il rilascio {precedente} e questo.",
  "context.rilascio.commit.nessuno_primo": "Nessun commit letto fino a questo rilascio.",
  "context.rilascio.commit.no_log":
    "Regia non ha ancora letto i commit di questo servizio: dopo una sincronizzazione completa del repository compariranno qui.",
  "context.rilascio.commit.parziale":
    "L'elenco può essere incompleto: Regia legge i commit dalla prima sincronizzazione (al massimo gli ultimi 90 giorni) e il rilascio precedente è più vecchio, oppure non c'è.",
  "context.rilascio.commit.troncato": "Mostrati i più recenti {mostrati} di {totale}.",
  "context.rilascio.commit.apri": "Apri il commit {sha}",
  "context.rilascio.cve.titolo": "Vulnerabilità rispetto alla {precedente}",
  "context.rilascio.cve.titolo_senza": "Vulnerabilità rispetto al rilascio precedente",
  "context.rilascio.cve.riepilogo": "{introdotte} introdotte, {chiuse} chiuse, {invariate} invariate.",
  "context.rilascio.cve.introdotte": "Introdotte",
  "context.rilascio.cve.chiuse": "Chiuse",
  "context.rilascio.cve.nessuna": "Nessuna",
  "context.rilascio.cve.altre": "…e altre {n} non mostrate.",
  "context.rilascio.cve.correzione": "correggibile con {versione}",
  "context.rilascio.cve.no_previous":
    "Primo rilascio osservato di questo servizio nell'ambiente: nessun rilascio precedente con cui confrontare le vulnerabilità.",
  "context.rilascio.cve.no_previous_scan": "Nessuna analisi della versione precedente: confronto non disponibile.",
  "context.rilascio.cve.no_current_scan": "Nessuna analisi di questa versione: confronto non disponibile.",
  "context.rilascio.sbom.titolo": "Pacchetti rispetto alla {precedente}",
  "context.rilascio.sbom.titolo_senza": "Pacchetti rispetto al rilascio precedente",
  "context.rilascio.sbom.riepilogo": "{aggiunti} aggiunti, {tolti} tolti, {cambiati} con la versione cambiata.",
  "context.rilascio.sbom.aggiunti": "Aggiunti",
  "context.rilascio.sbom.tolti": "Tolti",
  "context.rilascio.sbom.cambiati": "Versione cambiata",
  "context.rilascio.sbom.altri": "…e altri {n} non mostrati.",
  "context.rilascio.sbom.no_previous":
    "Primo rilascio osservato di questo servizio nell'ambiente: nessuna SBOM precedente con cui confrontare i pacchetti.",
  "context.rilascio.sbom.no_previous_sbom": "Nessuna SBOM della versione precedente: confronto non disponibile.",
  "context.rilascio.sbom.no_current_sbom": "Nessuna SBOM di questa versione: confronto non disponibile.",

  // --- Elenco dei rilasci: filtro per applicazione ---
  "context.filtro.applicazione": "Applicazione",
  "context.filtro.tutte": "Tutte le applicazioni",

  // --- Pipeline dei servizi (scheda produzione dell'applicazione) ---
  "context.pipeline.titolo": "Pipeline dei servizi",
  "context.pipeline.aiuto":
    "Per ogni servizio i workflow del repository, cosa li avvia e quali job eseguono, e gli ultimi esiti dei controlli che le pipeline hanno riportato a Regia.",
  "context.pipeline.workflow": "Workflow",
  "context.pipeline.esiti": "Ultimi esiti dei controlli",
  "context.pipeline.si_avvia": "Si avvia con:",
  "context.pipeline.job": "Job:",
  "context.pipeline.senza_dettagli": "Workflow generato da GitHub, senza un file da leggere.",
  "context.pipeline.disattivato": "disattivato",
  "context.pipeline.non_leggibili": "Elenco dei workflow non leggibile con questo collegamento.",
  "context.pipeline.non_leggibili_permesso": "Al collegamento GitHub serve il permesso «Actions» in lettura.",
  "context.pipeline.non_leggibili_repo": "Il repository non è visibile al collegamento.",
  "context.pipeline.non_letti":
    "L'elenco dei workflow non è ancora stato letto: serve un collegamento GitHub attivo e una sincronizzazione.",
  "context.pipeline.nessun_workflow": "Nessun workflow nel repository.",
  "context.pipeline.nessun_esito": "Nessun controllo riportato dalle pipeline negli ultimi 90 giorni.",
  "context.pipeline.aderenza_rimando":
    "Le pipeline osservate si vedono servizio per servizio nella scheda «Servizi e rilasci» di ogni applicazione, sezione «Pipeline dei servizi».",

  // --- Contesto dell'applicazione (scheda dell'applicazione) ---
  "context.app.titolo": "Contesto",
  "context.app.aiuto":
    "Ciò che Regia già sa di questa applicazione, raccolto dai connettori e dalle pipeline: niente da compilare a mano.",
  "context.app.descrizione": "Descrizione",
  "context.app.senza_descrizione": "Nessuna descrizione.",
  "context.app.team": "Team proprietario",
  "context.app.senza_team": "Nessun team proprietario.",
  "context.app.criticita": "Criticità",
  "context.app.dati": "Dati",
  "context.app.repository": "Repository",
  "context.app.senza_repository":
    "Nessun repository collegato: collega l'applicazione a un repository dal connettore GitHub o Gitea.",
  "context.app.ramo": "ramo {ramo}",
  "context.app.archiviato": "archiviato",
  "context.app.privato": "privato",
  "context.app.senza_descrizione_repo": "Il repository non ha una descrizione.",
  "context.app.servizi": "Servizi",
  "context.app.senza_servizi": "Nessun servizio: arrivano dalle pipeline e dai connettori.",
  "context.app.ultimo_rilascio": "Ultimo rilascio",
  "context.app.senza_rilascio": "Nessun rilascio osservato.",
  "context.app.rilascio_valore": "{servizio} {versione} in {ambiente}, {quando}",
  "context.app.produzione": "In produzione",
  "context.app.senza_produzione": "Nessuna versione in produzione osservata.",
  "context.app.produzione_valore": "{servizio} {versione} in {ambiente} da {quando}",
  "context.app.vulnerabilita": "Vulnerabilità aperte",
  "context.app.vuln_critiche": { one: "{count} critica", other: "{count} critiche" },
  "context.app.vuln_alte": { one: "{count} alta", other: "{count} alte" },
  "context.app.vuln_nessuna": "Nessuna critica o alta aperta.",
  "context.app.vuln_vedi": "Vedi le vulnerabilità",
  "context.app.vedi_produzione": "Servizi e rilasci",
} satisfies Source;
