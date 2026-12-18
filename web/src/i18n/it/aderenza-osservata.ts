// Aderenza della pipeline (/devsecops/aderenza, web/src/pages/PipelineAdherence.tsx): cosa fanno
// oggi le pipeline, anche senza politica, e la politica precompilata da quello che si vede
// (letta dall'editor in web/src/pages/PipelinePolicy.tsx).
import type { Source } from "../types";

export default {
  "aderenza.osservata.titolo": "Cosa fanno oggi le pipeline",
  "aderenza.osservata.aiuto_senza_politica":
    "Una riga per servizio: cosa ha riportato la sua pipeline negli ultimi 90 giorni.",
  "aderenza.osservata.aiuto_con_politica":
    "Una riga per servizio: cosa ha riportato la sua pipeline negli ultimi 90 giorni, anche ciò che la politica non chiede.",
  "aderenza.osservata.mostra": "Mostra cosa fanno oggi le pipeline",
  "aderenza.osservata.crea": "Crea la politica da quello che vedo",
  "aderenza.osservata.aggiorna": "Proponi la politica da quello che vedo",
  "aderenza.osservata.crea_aiuto":
    "Apre l'editor della politica già compilato: ogni controllo che gira è in avviso, o blocca se una pipeline lo dichiara bloccante; quello che non gira è spento. Scegli tu cosa è bloccante, guarda l'anteprima e salva.",
  "aderenza.osservata.aggiorna_aiuto":
    "Apre l'editor con la politica salvata più i controlli che girano e che la politica non conosce, e accende quelli spenti che girano. Niente si abbassa; salvi tu dopo l'anteprima.",
  "aderenza.osservata.solo_chi_configura": "Solo chi configura il DevSecOps può creare la politica.",
  "aderenza.osservata.nessun_dato":
    "Nessuna pipeline manda ancora dati a Regia: né esiti dei controlli, né analisi delle vulnerabilità, né SBOM, né rilasci.",
  "aderenza.osservata.silenziosi": {
    one: "{count} servizio non ha mai mandato niente:",
    other: "{count} servizi non hanno mai mandato niente:",
  },
  "aderenza.osservata.troncato": "Elenco limitato ai primi 400 servizi.",
  "aderenza.osservata.controlli": "Controlli che girano",
  "aderenza.osservata.servizi_n": { one: "{count} servizio", other: "{count} servizi" },
  "aderenza.osservata.bloccante_n": { one: "{count} bloccante", other: "{count} bloccanti" },
  "aderenza.osservata.sconosciuto": "nuovo per il catalogo",
  "aderenza.osservata.nessun_controllo": "Nessun esito dei controlli negli ultimi 90 giorni.",
  "aderenza.osservata.ultima_esecuzione": "ultima esecuzione {quando}",
  "aderenza.osservata.esecuzioni": { one: "{count} esecuzione in 90 giorni", other: "{count} esecuzioni in 90 giorni" },
  "aderenza.osservata.esito.passed": "passato",
  "aderenza.osservata.esito.failed": "fallito",
  "aderenza.osservata.esito.skipped": "saltato",
  "aderenza.osservata.esito.not_run": "non eseguito",
  "aderenza.osservata.verdetto.passed": "passata",
  "aderenza.osservata.verdetto.failed": "fallita",
  "aderenza.osservata.modo_non_dichiarato": "modalità non dichiarata",
  "aderenza.osservata.da_esecuzione": "dall'esecuzione {run}",
  "aderenza.osservata.da_esecuzione_ref": "dall'esecuzione {run} su {ref}",
  "aderenza.osservata.apri_esecuzione": "esecuzione",
  "aderenza.osservata.come_arriva": "arriva come «{nome}»",
  "aderenza.osservata.analisi": "Analisi delle vulnerabilità",
  "aderenza.osservata.analisi_valore": "{versione}, {quando} ({scanner})",
  "aderenza.osservata.sbom": "SBOM",
  "aderenza.osservata.sbom_valore": "{versione}, {quando} ({formato})",
  "aderenza.osservata.rilascio": "Ultimo rilascio",
  "aderenza.osservata.rilascio_valore": "{versione} in {ambiente}, {quando}",
  "aderenza.osservata.mai": "mai",
  "aderenza.osservata.a_parte":
    "Analisi delle vulnerabilità, SBOM e rilasci arrivano a parte, non come controlli: la politica guarda i controlli.",
  "aderenza.osservata.precompilata":
    "Politica precompilata da quello che fanno oggi le pipeline: scegli cosa è bloccante, guarda l'anteprima e salva.",
  "aderenza.osservata.nota": "Creata da quello che fanno le pipeline",
  "aderenza.guida.titolo": "A cosa serve questa pagina",
  "aderenza.guida.cosa":
    "Qui stabilisci quali controlli deve eseguire ogni pipeline (test, qualità del codice, analisi delle vulnerabilità…) e vedi, servizio per servizio, chi li esegue e chi no. Regia non esegue build né scansioni: legge gli esiti che le pipeline le mandano.",
  "aderenza.guida.passo1":
    "Guarda la tabella qui sotto: è quello che le pipeline fanno già oggi, senza che tu abbia configurato niente.",
  "aderenza.guida.passo2":
    "Crea la politica: scegli quali controlli sono obbligatori e quali bloccano il rilascio, anche in modo diverso per le applicazioni più critiche.",
  "aderenza.guida.passo3":
    "Torna qui: ogni applicazione risulta aderente, parziale o fuori politica, con l'elenco di ciò che manca e la pull request per adeguarla.",
  "aderenza.famiglia.build": "Build",
  "aderenza.famiglia.test": "Test",
  "aderenza.famiglia.quality": "Qualità del codice",
  "aderenza.famiglia.vuln": "Vulnerabilità",
  "aderenza.famiglia.sbom": "SBOM",
  "aderenza.famiglia.deploy": "Rilascio e deploy",
  "aderenza.famiglia.updates": "Aggiornamenti",
  "aderenza.famiglia.other": "Altri job",
  "aderenza.matrice.servizio": "Servizio",
  "aderenza.matrice.ultima": "Ultima esecuzione",
  "aderenza.matrice.mai_eseguita": "nessuna in 90 giorni",
  "aderenza.matrice.si": "c'è ed è passato",
  "aderenza.matrice.nessuno": "la pipeline non lo riporta",
  "aderenza.matrice.da_dato": "il dato è arrivato a Regia (analisi, SBOM o rilascio)",
  "aderenza.matrice.controlli_n": { one: "{count} controllo", other: "{count} controlli" },
  "aderenza.matrice.manca": "Non riportati: {elenco}",
  "aderenza.matrice.legenda":
    "✓ la pipeline lo esegue ed è passato · ✕ l'ultimo esito è fallito · «saltato» c'è ma non è stato eseguito · — la pipeline non lo riporta. Le colonne raggruppano i job per quello che fanno, letto dal nome; per Vulnerabilità, SBOM e Rilascio conta anche il dato arrivato a Regia.",
  "aderenza.dettaglio.titolo": "Dettaglio",
  "aderenza.nomi.titolo": {
    one: "Tutti i job riportati dalle pipeline ({count})",
    other: "Tutti i job riportati dalle pipeline ({count})",
  },
  "aderenza.nomi.aiuto":
    "I nomi così come arrivano dalle pipeline, riuniti per quello che fanno. Le varianti dello stesso job (per esempio le versioni di una matrice) contano come una voce.",
  "aderenza.nomi.varianti": { one: "{count} variante", other: "{count} varianti" },
  "aderenza.nomi.del_catalogo": "controllo della politica",
} satisfies Source;
