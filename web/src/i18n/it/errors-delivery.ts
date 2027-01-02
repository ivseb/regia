import type { Source } from "../types";

export default {
  // Errori del connettore ALM / Quality Center (sola lettura).
  "errors.alm.unit_not_found": "Unità di ALM inesistente.",
  "errors.alm.error": "ALM ha risposto con un errore.",

  // Messaggi dei campi bloccati per fase (internal/engine/fields/fields_blocks.go).
  "errors.validation.field_locked":
    "«{field}» è bloccato: {key} è in «{phase}» e il dato si modifica fino a «{until}». Per cambiarlo riporta {key} in «{until}» con «Correggi la fase».",
  "errors.validation.field_locked_roles":
    "«{field}» è bloccato: {key} è in «{phase}». Lo corregge, scrivendo il motivo, chi ha uno di questi ruoli: {who}.",
  "errors.validation.correction_reason":
    "{key} è in «{phase}» e {field} è bloccato: per correggerlo serve il motivo, che resta nella storia.",
  "errors.validation.field_locked_requester":
    "{key} è già in «{phase}»: chi l'ha aperta la modifica solo quando gli viene rimandata in «{until}».",
  "errors.validation.needed_by_phase":
    "«{field}» non si può svuotare: {key} è in «{phase}» e il dato serve da «{since}» in poi (controllo «{gate}»). Puoi cambiarlo; per toglierlo riporta {key} in «{until}» con «Correggi la fase».",
  "errors.validation.needed_always":
    "«{field}» non si può svuotare: {key} lo chiede fin da «{since}» (controllo «{gate}»). Puoi cambiarlo, non toglierlo.",
  "errors.validation.field_lock_no_proposal": "Non c'è una proposta di blocchi da decidere per questo tipo.",

  // Errori dei modelli di change standard e del CAB (docs/change-models.md).
  "errors.validation.cab.condition_invalid": "La condizione non è scritta bene: usa «campo: valore», uno per riga.",
  "errors.validation.cab.condition_unknown_fact": "La condizione usa un dato che il change non ha.",
  "errors.validation.cab.window_invalid":
    "La finestra non è valida: scegli almeno un giorno e un orario di inizio prima di quello di fine.",
  "errors.validation.cab.model_locked": "Il modello è già stato approvato: per cambiarlo riaprilo come bozza.",
  "errors.validation.cab.revocation_not_possible":
    "Si può proporre la revoca solo di un modello approvato e non già in revoca.",
  "errors.validation.cab.outcome_not_allowed": "Questo punto non ammette questo esito.",

  // Errore del cancello di fase: il testo per chi non è tecnico (engine/transitions.go, validation.transition_gate).
  "errors.validation.transition_gate":
    "Non si può ancora passare alla fase successiva: manca qualcosa. I punti da completare sono elencati sotto il pulsante del passaggio; sistemali e riprova.",

  // Errori del change di esercizio (docs/change.md).
  "errors.validation.change.number_taken": "Il numero {number} è già di un altro change.",
  "errors.validation.change.application":
    "Indica applicazioni del catalogo: un elemento di un altro tipo non si può collegare.",
  "errors.validation.change.window": "Data e ora non valide: usa il formato 2026-12-12T22:00:00+01:00.",
  "errors.validation.change.plan_closed":
    "Finestra e piano si scrivono finché il change è «Registrato», cioè prima di chiedere l'autorizzazione.",
  "errors.validation.change.window_order": "La fine della finestra deve venire dopo l'inizio.",
  "errors.validation.change.verifications_closed": "Le verifiche si registrano mentre il change è in osservazione.",
  "errors.validation.change.verification_outcome": "Esito non ammesso: da fare, ok, ko oppure non applicabile.",
  "errors.validation.change.verification_remove": "Si toglie solo una voce non ancora decisa.",
  "errors.validation.change.links_closed": "Le applicazioni si cambiano finché il change non è chiuso.",

  // Errori delle correzioni giudicate (internal/modules/devsecops/metrics/fixes.go, remedy/fixview.go).
  "errors.validation.devsecops.fix_matrix":
    "La tabella va compilata tutta: verde, giallo o rosso per ogni strada e criticità.",
  "errors.validation.devsecops.fix_too_many": "Al massimo {max} librerie per tentativo di correzione.",
  "errors.validation.devsecops.fix_strategy":
    "Libreria {item}: strada non valida (lockfile, direct, parent, major, override, base_image, os_packages, remove).",
  "errors.validation.devsecops.fix_not_pending": "Questa correzione non aspetta una firma.",
  "errors.validation.devsecops.fix_cannot_decide": "Non puoi firmare questa correzione.",
  "errors.validation.devsecops.fix_red_security": "Una correzione rossa la firma chi fa sicurezza.",
  "errors.validation.devsecops.fix_same_person": "Hai già firmato: serve la firma di un'altra persona.",
  "errors.validation.devsecops.fix_not_withdrawable": "La correzione è già chiusa: non si può ritirare.",

  // Errori dei blocchi dei rilasci condivisi (internal/modules/devsecops/plan/change_window.go).
  "errors.validation.devsecops.blackout_dates":
    "Un blocco ha date non valide: servono AAAA-MM-GG e la data di inizio non dopo quella di fine.",
  "errors.validation.devsecops.blackout_envs": "Al massimo 20 ambienti per blocco.",

  // Errori del piano documentale e dei modelli di piano (internal/modules/docplan, internal/modules/projects/plan/plan_models.go).
  "errors.validation.docplan.format": "Il file non è un piano documentale di Regia.",
  "errors.validation.docplan.too_many": "Troppi documenti nel piano.",
  "errors.validation.docplan.space": "Lo spazio dei documenti non esiste.",
  "errors.validation.docplan.condition": "La condizione non è valida: scrivi «campo: valore».",
  "errors.validation.projects.template_when": "La condizione di una fase non è valida.",
  "errors.validation.docplan.role": "Il ruolo indicato non esiste tra i ruoli del progetto.",
  "errors.validation.docplan.group": "Il gruppo indicato non esiste.",
  "errors.validation.docplan.template": "Il modello di pagina indicato non esiste.",
  "errors.validation.docplan.key_format":
    "La chiave ha lettere minuscole, cifre e trattini bassi, iniziando con una lettera.",
  "errors.validation.docplan.complete_controlled":
    "Il documento ha un approvatore: lo chiude l'approvazione, non l'autore.",
  "errors.validation.docplan.complete_status": "Il documento non si può segnare completo in questo stato.",
  "errors.validation.docplan.complete_no_version": "Salva almeno una versione della pagina prima di segnarla completa.",
  "errors.validation.docplan.author_no_review":
    "Il documento non ha approvatori: non va in revisione, si segna completato.",
  "errors.validation.docplan.author_not_draft": "Il documento si manda in revisione dalla bozza.",
  "errors.validation.docplan.author_blocked": "Non si può ancora mandare in revisione: {reasons}.",
  "errors.validation.docplan.author_no_version":
    "Scrivi e salva almeno una versione del testo prima di mandarlo in revisione.",
  "errors.validation.projects.gate_docs_missing":
    "La fase «{phase}» ha ancora {count} documenti da completare: {documents}.",
  "errors.validation.projects.template_key":
    "La chiave del modello ha lettere minuscole, cifre e trattini bassi, iniziando con una lettera.",
  "errors.validation.projects.template_system": "I modelli di sistema non si cambiano.",
  "errors.validation.projects.deliverable_internal":
    "Questo è un documento interno del piano: si segue dalla sua pagina.",
  "errors.validation.docplan.remind_status": "Si sollecita solo un documento ancora da scrivere o da completare.",
  "errors.validation.docplan.remind_no_author":
    "Il documento non ha un autore da sollecitare: indicalo nelle persone del progetto.",

  // Errori della modifica sul posto e della registrazione a mano di un rilascio pianificato
  // (internal/modules/devsecops/release/plans_manual.go).
  "errors.validation.devsecops.plan_in_asset":
    "Questo rilascio fa parte del rilascio di un asset: si modifica da «Modifica il rilascio» dell'asset.",
  "errors.validation.devsecops.release_manual_future": "La data è nel futuro: si registra un rilascio quando è uscito.",
  "errors.validation.devsecops.manual_needs_application":
    "Il rilascio pianificato non dice quale applicazione esce: per registrarlo a mano serve l'applicazione.",
  "errors.validation.devsecops.manual_service_required":
    "L'applicazione ha più servizi ({services}): scegli quale è uscito.",
  "errors.validation.devsecops.manual_gate_failed": "Il gate di rilascio blocca {version} in {environment}: {reasons}",
  "errors.validation.devsecops.release_voided": "La registrazione di questo rilascio è stata annullata.",
  "errors.validation.devsecops.release_not_manual":
    "Si annulla solo un rilascio registrato a mano: questo è arrivato da una pipeline.",

  // Errori dei rilievi inseriti a mano (internal/modules/devsecops/vulns/vulnmanual.go, ops.go).
  "errors.validation.devsecops.import_nothing":
    "Nei fogli non ci sono risultati di Checkmarx: servono almeno le colonne con il progetto, la gravità e il problema.",
  "errors.validation.devsecops.import_too_many": "Troppi progetti in una volta: al massimo {max}.",
  "errors.validation.devsecops.import_project": "Nei fogli non c'è il progetto {project}.",
  "errors.validation.devsecops.import_same_part":
    "Due righe finiscono nella parte {service}: la seconda cancellerebbe la prima. Scegline una o cambia nome.",
  "errors.validation.devsecops.import_other_app":
    "La parte {service} è già di un'altra applicazione: usa un altro nome.",
  "errors.validation.devsecops.import_cannot_create":
    "La parte {service} non è di nessuna applicazione: la collega chi configura DevSecOps.",
  "errors.devsecops.import_too_large": "I fogli superano 40 MB: importali in più volte.",
  "errors.devsecops.import_files": "Scegli da uno a dieci fogli Excel.",
  "errors.validation.devsecops.import_unreadable": "{file} non è un foglio Excel (.xlsx) che riesco a leggere.",
  "errors.validation.devsecops.manual_future": "La data del rilievo non può essere nel futuro.",
  "errors.validation.devsecops.manual_duplicate":
    "Su questa applicazione c'è già un rilievo con questo identificativo.",
  "errors.validation.devsecops.manual_no_fix":
    "Un rilievo inserito a mano non ha un servizio: la correzione non si prepara da qui.",
  "errors.validation.devsecops.manual_only":
    "Si correggono solo i rilievi scritti a mano o venuti da un test: gli altri li riscrive il prossimo report dello scanner.",
  "errors.validation.devsecops.manual_closed": "Il rilievo è chiuso: riaprilo per correggerlo.",

  // Errori dei test di sicurezza pianificati e della verifica in blocco (internal/modules/sectest, requirements/verify_sectest.go).
  "errors.validation.sectest.already_booked": "C'è già un test di questo tipo in corso per l'applicazione.",
  "errors.validation.sectest.applications_required": "Indica almeno un'applicazione da provare.",
  "errors.validation.sectest.cadence": "La cadenza non è valida: i mesi vanno da 1 a 120 e la criticità deve esistere.",
  "errors.validation.sectest.checklist_open": "La preparazione non è finita: ci sono ancora voci da spuntare.",
  "errors.validation.sectest.concluded_locked": "Il test è concluso: si può cambiare solo il collegamento al rapporto.",
  "errors.validation.sectest.external_ref_duplicate": "Un altro test usa già questo riferimento del fornitore.",
  "errors.validation.sectest.finding_app": "L'applicazione del rilievo non fa parte del test.",
  "errors.validation.sectest.kind": "Il tipo di test è pentest, DAST, revisione del codice o audit.",
  "errors.validation.sectest.kind_locked": "Il tipo si cambia solo finché il test è richiesto.",
  "errors.validation.sectest.locked": "Il test è annullato: non si modifica più.",
  "errors.validation.sectest.not_concluded": "Il test non è concluso: si verifica dall'esito di un test concluso.",
  "errors.validation.sectest.outcome": "L'esito è superato, superato con rilievi o non superato.",
  "errors.validation.sectest.outcome_failed": "Il test non è superato: non chiude nessun requisito.",
  "errors.validation.sectest.outcome_required": "Per concludere indica l'esito del test.",
  "errors.validation.sectest.version_app": "La versione indicata non appartiene all'applicazione.",
  "errors.validation.sectest.window": "La finestra di esecuzione non è valida: la fine non può precedere l'inizio.",

  // Errori del tipo e del progetto del ciclo, dei criteri di uscita e dell'accettazione (internal/modules/testmgmt).
  "errors.validation.testing.copy_plan": "Scegli un ciclo diverso senza aggiungere altri casi o varianti.",
  "errors.validation.testing.signed_scope":
    "Il perimetro è già in accettazione o firmato. Crea un nuovo ciclo per un’altra consegna.",
  "errors.validation.testing.variant":
    "Inserisci una combinazione per riga, ad esempio ruolo=cliente, canale=app. Usa nomi distinti e al massimo 100 righe di 240 caratteri.",
  "errors.validation.testing.cycle_kind":
    "Il tipo di ciclo non è tra quelli previsti: sistema, integrazione, accettazione, regressione, prestazioni, sicurezza.",
  "errors.validation.testing.project_type": "L'elemento indicato non è un progetto.",
  "errors.validation.testing.exit_criteria":
    "I criteri di uscita non sono validi: i numeri vanno da 0 a 100000 e la percentuale da 0 a 100.",
  "errors.validation.testing.exit_not_met": "Non si può chiedere l'accettazione: {lines}",
  "errors.validation.testing.acceptance_locked":
    "L'accettazione è già stata chiesta o firmata: il tipo e il progetto del ciclo non si cambiano.",
  "errors.validation.testing.acceptance_context":
    "Per chiedere la firma indica che cosa si consegna: il progetto, il change, oppure l'applicazione con la versione.",
  "errors.validation.testing.acceptance_signer":
    "Nessuno può ancora firmare: sull'applicazione «{application}» manca «{role}». Lo indica chi la gestisce, in «Persone e ruoli».",
  "errors.validation.testing.acceptance_signer_nowhere":
    "Nessuno può ancora firmare: manca «{role}». Indica l'applicazione del ciclo, oppure chiedi a chi conduce il change di collegarlo alla sua richiesta.",
  "errors.validation.testing.acceptance_self":
    "L'unica persona che può firmare sei tu, e chi chiede non firma: falla chiedere a un'altra persona che gestisce i test.",
  "errors.validation.testing.acceptance_results":
    "Il ciclo importato non ha ancora esiti: si aggiungono ripetendo l'importazione dallo strumento di origine.",
  "errors.validation.testing.import_accepted":
    "La migrazione non si annulla: per alcuni dei suoi cicli è già stata chiesta la firma del business ({count}).",
  "errors.validation.testing.acceptance_kind": "L'accettazione si chiede solo per i cicli di tipo accettazione.",
  "errors.validation.testing.acceptance_signed": "Il ciclo è già firmato.",
  "errors.validation.testing.acceptance_empty": "Il ciclo non ha nessun caso pianificato.",
  "errors.validation.testing.acceptance_off": "Le approvazioni non sono attive in questa organizzazione.",
  "errors.validation.testing.acceptance_no_approvers":
    "Nessuno può ancora firmare: «Chi approva» non indica una persona per l'accettazione dei test. Lo sistema chi amministra l'organizzazione.",

  // Errori della gestione dei test (docs/development/test-management.md).
  "errors.validation.testing.ai_nothing": "Scegli almeno una proposta da creare o da scartare.",
  "errors.validation.testing.regression_application":
    "Indica l'applicazione del ciclo: serve per sapere cosa è cambiato.",
  "errors.validation.testing.ai_title": "Il titolo del caso è vuoto.",
  "errors.validation.testing.not_ready": "La gestione dei test non è ancora preparata in questa organizzazione.",
  "errors.validation.testing.space_kind": "I casi di test stanno negli spazi di lavoro.",
  "errors.validation.testing.folder_name": "Il nome della cartella non può contenere «/».",
  "errors.validation.testing.folder_exists": "C'è già una cartella con questo nome qui.",
  "errors.validation.testing.folder_parent":
    "Cartella non valida: deve stare nello stesso spazio e non dentro sé stessa.",
  "errors.validation.testing.folder_depth": "Troppi livelli di cartelle.",
  "errors.validation.testing.folder_not_empty": "La cartella contiene casi o sottocartelle: spostali prima.",
  "errors.validation.testing.step_action": "Ogni passo ha un'azione.",
  "errors.validation.testing.too_many_steps": "Al massimo 200 passi.",
  "errors.validation.testing.kind": "Tipo di caso non valido.",
  "errors.validation.testing.application": "Applicazione inesistente.",
  "errors.validation.testing.automation_exists": "C'è già un caso con questo identificativo per l'applicazione.",
  "errors.validation.testing.version_conflict": "Qualcuno ha cambiato i passi nel frattempo: ricarica e riprova.",
  "errors.validation.testing.imported":
    "Il ciclo è importato: nome, date ed esiti restano quelli dello strumento di origine. Qui si indicano solo il tipo e che cosa si consegna.",
  "errors.validation.testing.cover_target":
    "Un caso verifica una story, un'epic, un bug o un requisito, non un altro caso.",
  "errors.validation.testing.cycle_status": "Stato del ciclo non valido.",
  "errors.validation.testing.case_obsolete": "Un caso obsoleto non si pianifica.",
  "errors.validation.testing.member": "Persona inesistente.",
  "errors.validation.testing.too_many_items": "Al massimo 2000 casi per ciclo.",
  "errors.validation.testing.item_has_runs":
    "Il caso ha già esecuzioni nel ciclo: segnalo come non applicabile invece di toglierlo.",
  "errors.validation.testing.cycle_closed": "Il ciclo è chiuso: riaprilo per eseguire.",
  "errors.validation.testing.case_missing": "Il caso di test non c'è più.",
  "errors.validation.testing.run_done": "L'esecuzione è conclusa: avviane una nuova.",
  "errors.validation.testing.step_status": "Esito del passo non valido.",
  "errors.validation.testing.run_status": "Esito non valido: con un passo non superato l'esecuzione non è superata.",
  "errors.validation.testing.run_has_bugs": "Dall'esecuzione sono nati dei bug: concludila invece di annullarla.",
  "errors.validation.testing.step_has_bug": "Il passo ha già il suo bug.",
  "errors.validation.testing.bug_space": "In questo spazio non puoi aprire bug.",
  "errors.validation.testing.source": "Strumento dei test non valido.",
  "errors.validation.testing.junit": "Il file non è un JUnit XML leggibile.",
  "errors.validation.testing.junit_empty": "Il file non contiene test.",
  "errors.validation.testing.junit_too_many": "Al massimo 5000 test per file: dividi il file.",
  "errors.validation.testing.junit_space": "Non c'è uno spazio di lavoro per i casi automatici: indicalo.",
  "errors.validation.testing.alm_unavailable": "Il connettore ALM non è disponibile in questa istanza.",
  "errors.validation.testing.alm_project": "Il progetto non è tra quelli dell'integrazione ALM.",
  "errors.validation.testing.alm_session": "Accesso ad ALM non riuscito: prova la connessione nel connettore.",
  "errors.validation.testing.alm_busy": "C'è già una migrazione in corso per questo progetto.",
  "errors.validation.testing.alm_not_running": "La migrazione non è in corso.",
} satisfies Source;
