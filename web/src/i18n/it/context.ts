// Cosa è stato rilasciato (pagina di un rilascio), filtro per applicazione dell'elenco dei
// rilasci, pipeline di un servizio e contesto dell'applicazione.
import type { Source } from "../types";

export default {
  "context.source.default": "Predefinito del repository",
  "context.source.branch": "Ramo di analisi",
  "context.source.allowed": "Discovery autorizzata",
  "context.source.denied": "Escluso da Discovery",
  "context.source.inactive": "Collegamento inattivo",
  "context.source.edit": "Configura",
  "context.source.add": "Collega repository GitHub",
  "context.source.saved": "Collegamento aggiornato.",
  "context.source.origin": "Origine del codice",
  "context.source.integration": "Integrazione GitHub aziendale",
  "context.source.public": "GitHub pubblico in sola lettura",
  "context.source.url": "URL pubblico https://github.com/organizzazione/repository",
  "context.source.search": "Cerca tra i repository disponibili",
  "context.source.choose": "Seleziona un repository",
  "context.source.empty":
    "Nessun repository disponibile. Controlla in Configurazione → Integrazioni → GitHub che la connessione sia attiva e la ricerca dei repository sia aggiornata.",
  "context.source.more": "Primi 30 risultati. Restringi la ricerca.",
  "context.source.help":
    "Lascia vuoto per seguire il ramo predefinito. Il ramo di analisi non cambia le pipeline. Se il ramo scelto manca, Regia interrompe la lettura.",
  "context.source.allow":
    "Autorizza Discovery a leggere il codice nelle analisi personali degli amministratori. L’invio degli estratti all’AI richiede conferma.",
  "context.source.remove": "Scollega il repository pubblico da questa applicazione",
  "context.source.reason": "Motivazione per il registro (almeno 10 caratteri)",
  "context.source.save": "Salva configurazione",
  "context.source.cancel": "Annulla",
  // --- Pagina di un rilascio: «Cosa è stato rilasciato» ---
  "context.rilascio.titolo": "Cosa è stato rilasciato",
  "context.rilascio.aiuto":
    "Tutto ciò che è cambiato fra il rilascio precedente di questo servizio nello stesso ambiente e questo, anche se i commit non citano elementi di Regia.",
  "context.rilascio.commit.titolo": "Commit",
  "context.rilascio.commit.count": { one: "{count} commit", other: "{count} commit" },
  "context.rilascio.commit.nessuno": "Nessun commit fra il rilascio {precedente} e questo.",
  "context.rilascio.commit.none_first": "Nessun commit letto fino a questo rilascio.",
  "context.rilascio.commit.no_log":
    "Regia non ha ancora letto i commit di questo servizio: dopo una sincronizzazione completa del repository compariranno qui.",
  "context.rilascio.commit.parziale":
    "L'elenco può essere incompleto: Regia legge i commit dalla prima sincronizzazione (al massimo gli ultimi 90 giorni) e il rilascio precedente è più vecchio, oppure non c'è.",
  "context.rilascio.commit.truncated": "Mostrati i più recenti {mostrati} di {totale}.",
  "context.rilascio.commit.open": "Apri il commit {sha}",
  "context.rilascio.cve.titolo": "Vulnerabilità rispetto alla {precedente}",
  "context.rilascio.cve.title_without": "Vulnerabilità rispetto al rilascio precedente",
  "context.rilascio.cve.riepilogo": "{introdotte} introdotte, {chiuse} chiuse, {invariate} invariate.",
  "context.rilascio.cve.introduced": "Introdotte",
  "context.rilascio.cve.chiuse": "Chiuse",
  "context.rilascio.cve.nessuna": "Nessuna",
  "context.rilascio.cve.altre": "…e altre {n} non mostrate.",
  "context.rilascio.cve.correzione": "correggibile con {versione}",
  "context.rilascio.cve.no_previous":
    "Primo rilascio osservato di questo servizio nell'ambiente: nessun rilascio precedente con cui confrontare le vulnerabilità.",
  "context.rilascio.cve.no_previous_scan": "Nessuna analisi della versione precedente: confronto non disponibile.",
  "context.rilascio.cve.no_current_scan": "Nessuna analisi di questa versione: confronto non disponibile.",
  "context.rilascio.sbom.titolo": "Pacchetti rispetto alla {precedente}",
  "context.rilascio.sbom.title_without": "Pacchetti rispetto al rilascio precedente",
  "context.rilascio.sbom.riepilogo": "{aggiunti} aggiunti, {tolti} tolti, {cambiati} con la versione cambiata.",
  "context.rilascio.sbom.added_pl": "Aggiunti",
  "context.rilascio.sbom.removed": "Tolti",
  "context.rilascio.sbom.changed_pl": "Versione cambiata",
  "context.rilascio.sbom.others_m": "…e altri {n} non mostrati.",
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
  "context.pipeline.starts": "Si avvia con:",
  "context.pipeline.job": "Job:",
  "context.pipeline.no_details": "Workflow generato da GitHub, senza un file da leggere.",
  "context.pipeline.deactivated": "disattivato",
  "context.pipeline.unreadable": "Elenco dei workflow non leggibile con questo collegamento.",
  "context.pipeline.unreadable_permission": "Al collegamento GitHub serve il permesso «Actions» in lettura.",
  "context.pipeline.unreadable_repo": "Il repository non è visibile al collegamento.",
  "context.pipeline.unread":
    "L'elenco dei workflow non è ancora stato letto: serve un collegamento GitHub attivo e una sincronizzazione.",
  "context.pipeline.no_workflow": "Nessun workflow nel repository.",
  "context.pipeline.no_outcome": "Nessun controllo riportato dalle pipeline negli ultimi 90 giorni.",
  "context.pipeline.adherence_pointer":
    "Le pipeline osservate si vedono servizio per servizio nella scheda «Servizi e rilasci» di ogni applicazione, sezione «Pipeline dei servizi».",

  // --- Contesto dell'applicazione (scheda dell'applicazione) ---
  "context.app.titolo": "Contesto",
  "context.app.aiuto":
    "Qui trovi il codice, i servizi e le versioni dell’applicazione. Le pipeline aggiornano i dati di rilascio.",
  "context.app.descrizione": "Descrizione",
  "context.app.no_description": "Nessuna descrizione.",
  "context.app.team": "Team proprietario",
  "context.app.no_team": "Nessun team proprietario.",
  "context.app.criticita": "Criticità",
  "context.app.dati": "Dati",
  "context.app.repository": "Repository",
  "context.app.no_repository": "Nessun repository collegato.",
  "context.app.ramo": "ramo {ramo}",
  "context.app.archiviato": "archiviato",
  "context.app.private": "privato",
  "context.app.no_repo_description": "Il repository non ha una descrizione.",
  "context.app.servizi": "Servizi",
  "context.app.no_services": "Nessun servizio: arrivano dalle pipeline e dai connettori.",
  "context.app.ultimo_rilascio": "Ultimo rilascio",
  "context.app.no_release": "Nessun rilascio osservato.",
  "context.app.release_value": "{servizio} {versione} in {ambiente}, {quando}",
  "context.app.produzione": "In produzione",
  "context.app.no_production": "Nessuna versione in produzione osservata.",
  "context.app.production_value": "{servizio} {versione} in {ambiente} da {quando}",
  "context.app.vulnerabilita": "Vulnerabilità aperte",
  "context.app.vuln_critiche": { one: "{count} critica", other: "{count} critiche" },
  "context.app.vuln_alte": { one: "{count} alta", other: "{count} alte" },
  "context.app.vuln_nessuna": "Nessuna critica o alta aperta.",
  "context.app.vuln_vedi": "Vedi le vulnerabilità",
  "context.app.see_production": "Servizi e rilasci",
} satisfies Source;
