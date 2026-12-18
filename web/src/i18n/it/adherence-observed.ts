// Aderenza della pipeline (/devsecops/adherence, web/src/pages/PipelineAdherence.tsx): cosa fanno
// oggi le pipeline, anche senza politica, e la politica precompilata da quello che si vede
// (letta dall'editor in web/src/pages/PipelinePolicy.tsx).
import type { Source } from "../types";

export default {
  "adherence.osservata.titolo": "Cosa fanno oggi le pipeline",
  "adherence.osservata.aiuto_senza_politica":
    "Una riga per servizio: cosa ha riportato la sua pipeline negli ultimi 90 giorni.",
  "adherence.osservata.aiuto_con_politica":
    "Una riga per servizio: cosa ha riportato la sua pipeline negli ultimi 90 giorni, anche ciò che la politica non chiede.",
  "adherence.osservata.mostra": "Mostra cosa fanno oggi le pipeline",
  "adherence.osservata.crea": "Crea la politica da quello che vedo",
  "adherence.osservata.aggiorna": "Proponi la politica da quello che vedo",
  "adherence.osservata.crea_aiuto":
    "Apre l'editor della politica già compilato: ogni controllo che gira è in avviso, o blocca se una pipeline lo dichiara bloccante; quello che non gira è spento. Scegli tu cosa è bloccante, guarda l'anteprima e salva.",
  "adherence.osservata.aggiorna_aiuto":
    "Apre l'editor con la politica salvata più i controlli che girano e che la politica non conosce, e accende quelli spenti che girano. Niente si abbassa; salvi tu dopo l'anteprima.",
  "adherence.osservata.solo_chi_configura": "Solo chi configura il DevSecOps può creare la politica.",
  "adherence.osservata.nessun_dato":
    "Nessuna pipeline manda ancora dati a Regia: né esiti dei controlli, né analisi delle vulnerabilità, né SBOM, né rilasci.",
  "adherence.osservata.silenziosi": {
    one: "{count} servizio non ha mai mandato niente:",
    other: "{count} servizi non hanno mai mandato niente:",
  },
  "adherence.osservata.troncato": "Elenco limitato ai primi 400 servizi.",
  "adherence.osservata.controlli": "Controlli che girano",
  "adherence.osservata.servizi_n": { one: "{count} servizio", other: "{count} servizi" },
  "adherence.osservata.bloccante_n": { one: "{count} bloccante", other: "{count} bloccanti" },
  "adherence.osservata.sconosciuto": "nuovo per il catalogo",
  "adherence.osservata.nessun_controllo": "Nessun esito dei controlli negli ultimi 90 giorni.",
  "adherence.osservata.ultima_esecuzione": "ultima esecuzione {quando}",
  "adherence.osservata.esecuzioni": {
    one: "{count} esecuzione in 90 giorni",
    other: "{count} esecuzioni in 90 giorni",
  },
  "adherence.osservata.esito.passed": "passato",
  "adherence.osservata.esito.failed": "fallito",
  "adherence.osservata.esito.skipped": "saltato",
  "adherence.osservata.esito.not_run": "non eseguito",
  "adherence.osservata.verdetto.passed": "passata",
  "adherence.osservata.verdetto.failed": "fallita",
  "adherence.osservata.modo_non_dichiarato": "modalità non dichiarata",
  "adherence.osservata.da_esecuzione": "dall'esecuzione {run}",
  "adherence.osservata.da_esecuzione_ref": "dall'esecuzione {run} su {ref}",
  "adherence.osservata.apri_esecuzione": "esecuzione",
  "adherence.osservata.come_arriva": "arriva come «{nome}»",
  "adherence.osservata.analisi": "Analisi delle vulnerabilità",
  "adherence.osservata.analisi_valore": "{versione}, {quando} ({scanner})",
  "adherence.osservata.sbom": "SBOM",
  "adherence.osservata.sbom_valore": "{versione}, {quando} ({formato})",
  "adherence.osservata.rilascio": "Ultimo rilascio",
  "adherence.osservata.rilascio_valore": "{versione} in {ambiente}, {quando}",
  "adherence.osservata.mai": "mai",
  "adherence.osservata.a_parte":
    "Analisi delle vulnerabilità, SBOM e rilasci arrivano a parte, non come controlli: la politica guarda i controlli.",
  "adherence.osservata.precompilata":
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
  "adherence.famiglia.build": "Build",
  "adherence.famiglia.test": "Test",
  "adherence.famiglia.quality": "Qualità del codice",
  "adherence.famiglia.vuln": "Vulnerabilità",
  "adherence.famiglia.sbom": "SBOM",
  "adherence.famiglia.deploy": "Rilascio e deploy",
  "adherence.famiglia.updates": "Aggiornamenti",
  "adherence.famiglia.other": "Altri job",
  "adherence.matrice.servizio": "Servizio",
  "adherence.matrice.ultima": "Ultima esecuzione",
  "adherence.matrice.mai_eseguita": "nessuna in 90 giorni",
  "adherence.matrice.si": "c'è ed è passato",
  "adherence.matrice.nessuno": "la pipeline non lo riporta",
  "adherence.matrice.da_dato": "il dato è arrivato a Regia (analisi, SBOM o rilascio)",
  "adherence.matrice.controlli_n": { one: "{count} controllo", other: "{count} controlli" },
  "adherence.matrice.manca": "Non riportati: {elenco}",
  "adherence.matrice.legenda":
    "✓ la pipeline lo esegue ed è passato · ✕ l'ultimo esito è fallito · «saltato» c'è ma non è stato eseguito · — la pipeline non lo riporta. Le colonne raggruppano i job per quello che fanno, letto dal nome; per Vulnerabilità, SBOM e Rilascio conta anche il dato arrivato a Regia.",
  "adherence.dettaglio.titolo": "Dettaglio",
  "adherence.nomi.titolo": {
    one: "Tutti i job riportati dalle pipeline ({count})",
    other: "Tutti i job riportati dalle pipeline ({count})",
  },
  "adherence.nomi.aiuto":
    "I nomi così come arrivano dalle pipeline, riuniti per quello che fanno. Le varianti dello stesso job (per esempio le versioni di una matrice) contano come una voce.",
  "adherence.nomi.varianti": { one: "{count} variante", other: "{count} varianti" },
  "adherence.nomi.del_catalogo": "controllo della politica",
} satisfies Source;
