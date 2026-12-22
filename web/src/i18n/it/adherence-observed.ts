// Aderenza della pipeline (/devsecops/adherence, web/src/pages/adherence/PipelineAdherence.tsx): cosa fanno
// oggi le pipeline, anche senza politica, e la politica precompilata da quello che si vede
// (letta dall'editor in web/src/pages/adherence/PipelinePolicy.tsx).
import type { Source } from "../types";

export default {
  "adherence.osservata.titolo": "Cosa fanno oggi le pipeline",
  "adherence.osservata.help_without_policy":
    "Una riga per servizio: cosa ha riportato la sua pipeline negli ultimi 90 giorni.",
  "adherence.osservata.help_with_policy":
    "Una riga per servizio: cosa ha riportato la sua pipeline negli ultimi 90 giorni, anche ciò che la politica non chiede.",
  "adherence.osservata.show": "Mostra cosa fanno oggi le pipeline",
  "adherence.osservata.crea": "Crea la politica da quello che vedo",
  "adherence.osservata.aggiorna": "Proponi la politica da quello che vedo",
  "adherence.osservata.create_help":
    "Apre l'editor della politica già compilato: ogni controllo che gira è in avviso, o blocca se una pipeline lo dichiara bloccante; quello che non gira è spento. Scegli tu cosa è bloccante, guarda l'anteprima e salva.",
  "adherence.osservata.refresh_help":
    "Apre l'editor con la politica salvata più i controlli che girano e che la politica non conosce, e accende quelli spenti che girano. Niente si abbassa; salvi tu dopo l'anteprima.",
  "adherence.osservata.only_who_configures": "Solo chi configura il DevSecOps può creare la politica.",
  "adherence.osservata.no_data":
    "Nessuna pipeline manda ancora dati a Regia: né esiti dei controlli, né analisi delle vulnerabilità, né SBOM, né rilasci.",
  "adherence.osservata.silent": {
    one: "{count} servizio non ha mai mandato niente:",
    other: "{count} servizi non hanno mai mandato niente:",
  },
  "adherence.osservata.truncated": "Elenco limitato ai primi 400 servizi.",
  "adherence.osservata.controlli": "Controlli che girano",
  "adherence.osservata.services_n": { one: "{count} servizio", other: "{count} servizi" },
  "adherence.osservata.blocking_n": { one: "{count} bloccante", other: "{count} bloccanti" },
  "adherence.osservata.sconosciuto": "nuovo per il catalogo",
  "adherence.osservata.no_control": "Nessun esito dei controlli negli ultimi 90 giorni.",
  "adherence.osservata.last_run": "ultima esecuzione {quando}",
  "adherence.osservata.executions": {
    one: "{count} esecuzione in 90 giorni",
    other: "{count} esecuzioni in 90 giorni",
  },
  "adherence.osservata.esito.passed": "passato",
  "adherence.osservata.esito.failed": "fallito",
  "adherence.osservata.esito.skipped": "saltato",
  "adherence.osservata.esito.not_run": "non eseguito",
  "adherence.osservata.verdetto.passed": "passata",
  "adherence.osservata.verdetto.failed": "fallita",
  "adherence.osservata.mode_not_declared": "modalità non dichiarata",
  "adherence.osservata.from_execution": "dall'esecuzione {run}",
  "adherence.osservata.from_execution_ref": "dall'esecuzione {run} su {ref}",
  "adherence.osservata.open_execution": "esecuzione",
  "adherence.osservata.how_it_arrives": "arriva come «{nome}»",
  "adherence.osservata.analisi": "Analisi delle vulnerabilità",
  "adherence.osservata.value_analysis": "{versione}, {quando} ({scanner})",
  "adherence.osservata.sbom": "SBOM",
  "adherence.osservata.sbom_value": "{versione}, {quando} ({formato})",
  "adherence.osservata.rilascio": "Ultimo rilascio",
  "adherence.osservata.release_value": "{versione} in {ambiente}, {quando}",
  "adherence.osservata.mai": "mai",
  "adherence.osservata.separately":
    "Analisi delle vulnerabilità, SBOM e rilasci arrivano a parte, non come controlli: la politica guarda i controlli.",
  "adherence.osservata.prefilled":
    "Politica precompilata da quello che fanno oggi le pipeline: scegli cosa è bloccante, guarda l'anteprima e salva.",
  "adherence.osservata.nota": "Creata da quello che fanno le pipeline",
  "adherence.guida.titolo": "A cosa serve questa pagina",
  "adherence.guida.cosa":
    "Qui stabilisci quali controlli deve eseguire ogni pipeline (test, qualità del codice, analisi delle vulnerabilità…) e vedi, servizio per servizio, chi li esegue e chi no. Regia non esegue build né scansioni: legge gli esiti che le pipeline le mandano.",
  "adherence.guida.passo1":
    "Guarda la tabella qui sotto: è quello che le pipeline fanno già oggi, senza che tu abbia configurato niente.",
  "adherence.guida.passo2":
    "Crea la politica: scegli quali controlli sono obbligatori e quali bloccano il rilascio, anche in modo diverso per le applicazioni più critiche.",
  "adherence.guida.passo3":
    "Torna qui: ogni applicazione risulta aderente, parziale o fuori politica, con l'elenco di ciò che manca e la pull request per adeguarla.",
  "adherence.family.build": "Build",
  "adherence.family.test": "Test",
  "adherence.family.quality": "Qualità del codice",
  "adherence.family.vuln": "Vulnerabilità",
  "adherence.family.sbom": "SBOM",
  "adherence.family.deploy": "Rilascio e deploy",
  "adherence.family.updates": "Aggiornamenti",
  "adherence.family.other": "Altri job",
  "adherence.matrice.servizio": "Servizio",
  "adherence.matrice.ultima": "Ultima esecuzione",
  "adherence.matrice.never_run": "nessuna in 90 giorni",
  "adherence.matrice.si": "c'è ed è passato",
  "adherence.matrice.nessuno": "la pipeline non lo riporta",
  "adherence.matrice.from_data": "il dato è arrivato a Regia (analisi, SBOM o rilascio)",
  "adherence.matrice.controls_n": { one: "{count} controllo", other: "{count} controlli" },
  "adherence.matrice.manca": "Non riportati: {elenco}",
  "adherence.matrice.legenda":
    "✓ la pipeline lo esegue ed è passato · ✕ l'ultimo esito è fallito · «saltato» c'è ma non è stato eseguito · — la pipeline non lo riporta. Le colonne raggruppano i job per quello che fanno, letto dal nome; per Vulnerabilità, SBOM e Rilascio conta anche il dato arrivato a Regia.",
  "adherence.dettaglio.titolo": "Dettaglio",
  "adherence.names.titolo": {
    one: "Tutti i job riportati dalle pipeline ({count})",
    other: "Tutti i job riportati dalle pipeline ({count})",
  },
  "adherence.names.aiuto":
    "I nomi così come arrivano dalle pipeline, riuniti per quello che fanno. Le varianti dello stesso job (per esempio le versioni di una matrice) contano come una voce.",
  "adherence.names.variants": { one: "{count} variante", other: "{count} varianti" },
  "adherence.names.of_catalog": "controllo della politica",
} satisfies Source;
