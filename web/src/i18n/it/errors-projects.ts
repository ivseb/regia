import type { Source } from "../types";

export default {
  // Errori dell'agenda prenotabile degli organi (internal/modules/governance/booking.go e slots.go).
  "errors.validation.calendar.nothing_to_create":
    "Non c'è nessuna seduta da creare: le date cadono in giorni di festa o l'organo ha già una seduta in quel momento.",
  "errors.validation.calendar.past": "La data è già passata: scegli un giorno futuro.",
  "errors.validation.calendar.seats_booked": "I posti non possono essere meno delle prenotazioni già fatte.",
  "errors.validation.calendar.series_too_long": "Una serie ha al massimo 60 sedute: scegli una data più vicina.",
  "errors.validation.calendar.taken":
    "L'organo ha già una seduta in quel momento: scegli un altro giorno o un'altra ora.",
  "errors.validation.calendar.until_before_start": "La serie deve finire dopo la prima seduta.",
  "errors.validation.agenda.not_bookable":
    "Questo organo non ha un'agenda prenotabile: si attiva nelle impostazioni dell'organo.",
  "errors.validation.agenda.not_a_window": "Questa seduta non è una finestra prenotabile.",
  "errors.validation.agenda.window_closed": "La finestra è {status}: non si prenota più.",
  "errors.validation.agenda.window_past": "La finestra è già passata: scegli una data futura.",
  "errors.validation.agenda.window_exists":
    "C'è già una finestra a quella data e ora: scegli un altro giorno o un'altra ora.",
  "errors.validation.agenda.window_full": "La finestra è piena: ci stanno {capacity} iniziative.",
  "errors.validation.agenda.element_type":
    "Un elemento di tipo «{type}» non si prenota: servono un progetto, una richiesta o un work package.",
  "errors.validation.agenda.already_booked":
    "{key} è già prenotato: annulla la prenotazione che c'è prima di sceglierne un'altra.",
  "errors.validation.agenda.attachment_invalid": "Uno degli allegati scelti non è dell'iniziativa.",
  "errors.validation.agenda.booking_locked": "La prenotazione non si annulla più: la seduta si è già tenuta.",
  "errors.validation.agenda.promise_before": "La data promessa non può essere prima della seduta.",
  "errors.validation.agenda.promise_after": "L'esito si promette e si consegna a seduta svolta.",
  "errors.validation.agenda.already_delivered": "L'esito è già stato consegnato.",
  "errors.validation.agenda.time_invalid": "L'ora non è valida: scrivila come ore e minuti, per esempio 10:00.",

  // Messaggi di validazione della board per team (colonne, bozza, modelli).
  "errors.validation.board.type_lacks_phase":
    "Un elemento di tipo {type} non ha fasi nella colonna «{column}»: assegna alla colonna una fase del suo processo o spostalo a mano.",
  "errors.validation.board.type_unknown": "Colonna «{name}»: il tipo {type} non è tra quelli della board.",
  "errors.validation.board.sort_invalid": "L'ordinamento della board può essere manuale o per scadenza.",
  "errors.validation.board.no_draft": "Non c'è una bozza da pubblicare: modifica prima le colonne.",
  "errors.validation.board.no_columns": "La board deve avere almeno una colonna.",
  "errors.validation.board.page_needs_all":
    "Le pagine per colonna valgono solo quando la board mostra tutto lo spazio, senza sprint.",
  "errors.validation.board.cursor": "La card da cui si riparte non è più in questa colonna: ricarica la board.",

  // Budget a tranche (internal/modules/projects/numbers/tranche.go): la quota oltre lo sbloccato e lo sblocco di una tranche.
  "errors.validation.projects.part_over_unlocked":
    "Con questa quota le parti arrivano a {total}, ma del budget approvato ({approved}) sono sbloccati {unlocked}: questa parte può avere al massimo {room}. Per andare oltre chiedi a chi governa il budget di sbloccare un'altra tranche.",
  "errors.validation.projects.additional_project_key": "La chiave di creazione del progetto deve essere un UUID.",
  "errors.validation.projects.tranche_amount": "L'importo della tranche deve essere maggiore di zero.",
  "errors.validation.projects.tranche_note": "La nota è troppo lunga (al massimo {max} caratteri).",
  "errors.validation.projects.tranche_off":
    "L'organizzazione non usa il budget a tranche: il budget approvato è già tutto disponibile.",
  "errors.validation.projects.tranche_no_budget":
    "Il progetto non ha ancora un budget approvato: non c'è niente da sbloccare.",
  "errors.validation.projects.tranche_over_approved":
    "Le tranche non superano il budget approvato ({approved}): già sbloccati {unlocked}, restano da sbloccare {room}.",
  "errors.validation.projects.tranche_calendar":
    "I soldi dei progetti si sbloccano a rate: sblocca la prossima in «Soldi del progetto».",
  "errors.validation.projects.tranche_closed": "Il progetto è chiuso o annullato: non si sbloccano altre tranche.",

  "errors.validation.finance.mapping_hours_or_minutes": "Mappa una sola colonna tra ore e minuti.",
  "errors.validation.finance.import_target": "La destinazione dell'import non è ammessa: costi oppure ore.",

  // Errori del lavoro gestibile dalla scheda (scadenza, etichette, spostamento, cambio di tipo, chi segue).
  "errors.validation.work.label_exists": "Esiste già un'etichetta «{name}».",
  "errors.validation.work.move_same_space": "È già nello spazio {space}.",
  "errors.validation.work.move_not_team_space": "Lo spazio di arrivo non è quello di un team.",
  "errors.validation.work.move_type_not_admitted": "Il team di {space} non lavora con questi tipi: {types}.",
  "errors.validation.work.change_type_parent":
    "Come {type} non può stare sotto {parent}: staccalo prima o scegli un altro tipo.",
  "errors.validation.work.change_type_children":
    "Come {type} non può avere i figli che ha: spostali o eliminali prima.",
  "errors.validation.work.change_type_key": "La chiave di un {type} è diversa: il tipo non si cambia da qui.",
  "errors.validation.work.change_type_same": "È già di tipo {type}.",
  "errors.validation.work.no_matching_phase":
    "Il processo di destinazione non ha una fase come «{phase}»: portalo prima in un'altra fase.",
  "errors.validation.assignee_cannot_read":
    "L'accesso è ristretto e questa persona non è fra chi lo vede. Aggiungila all'elenco, poi affidale il lavoro.",
  "errors.validation.watcher_cannot_read": "Questa persona non può leggere l'elemento: non lo vedrebbe.",
  "errors.validation.testing.run_imported": "L'esecuzione è stata importata: i bug restano dove sono.",
  "errors.validation.testing.not_a_bug": "Questo elemento non è un bug.",
  "errors.validation.testing.step_no_bug": "Il passo non ha un bug collegato.",

  // Errori dei tipi del lavoro: tipo non ammesso e archiviazione dei tipi di sistema.
  "errors.validation.work.item_type_invalid": "Tipo non ammesso: scegli tra {types}.",
  "errors.validation.type.archive_in_use": "Il tipo ha {count} elementi: si archivia solo quando non ne ha più.",

  // Errori di progetti e fornitori.
  "errors.validation.projects.revoke_reason": "Spiega perché l'accettazione va annullata.",
  "errors.validation.projects.revoke_status":
    "Si annulla solo un'accettazione: il SAL o il deliverable non è accettato.",
  "errors.validation.projects.contact_email": "Indirizzo email non valido.",
  "errors.validation.projects.contact_suspended": "Questa persona è sospesa: chiedi all'amministratore di riattivarla.",

  // Messaggi di validazione dei progetti: piano, dipendenze, avanzamento, cancelli di fase.
  "errors.validation.projects.dep_kind": "Tipo di dipendenza non ammesso: fine→inizio, inizio→inizio o fine→fine.",
  "errors.validation.projects.dep_lag": "Il ritardo va da 0 a 365 giorni lavorativi.",
  "errors.validation.projects.dep_self": "Una voce non può dipendere da sé stessa.",
  "errors.validation.projects.dep_unknown": "«{ref}» non è una voce di questo progetto.",
  "errors.validation.projects.gate_closed": "La fase «{phase}» ha un cancello da approvare prima di andare avanti.",
  "errors.validation.projects.gate_work_open":
    "Il cancello della fase «{phase}» si apre quando il lavoro della fase è concluso: c'è ancora del lavoro aperto.",
  "errors.validation.projects.gate_automatic_waiver":
    "Questo cancello non chiede firme, quindi nessuno può firmare una deroga. Se non serve, chi amministra può spegnerlo.",
  "errors.validation.projects.gate_no_policy":
    "Nessuna regola dice chi approva i cancelli di fase: impostala in «Chi approva».",
  "errors.validation.projects.gate_off": "La fase non ha un cancello di approvazione.",
  "errors.validation.projects.gate_status": "Il cancello è già in approvazione o approvato.",
  "errors.validation.projects.mode": "Modo di consegna non ammesso: agile, a cascata o fornitore.",
  "errors.validation.projects.no_approvals": "Il motore delle approvazioni non è disponibile.",
  "errors.validation.projects.percent": "La percentuale va da 0 a 100.",
  "errors.validation.projects.progress_milestone": "La milestone non avanza: si segna come raggiunta.",
  "errors.validation.projects.confidential_target":
    "Il progetto non eredita la riservatezza di questo Demand. Verifica gli accessi prima del trasferimento.",
  "errors.validation.projects.request_not_approved":
    "La richiesta non è ancora approvata: diventa un progetto dopo l'approvazione.",
  "errors.validation.projects.template": "Modello di progetto non ammesso: agile, a cascata, misto o commessa.",
  "errors.validation.projects.weight": "Il peso deve essere maggiore di zero.",
  "errors.validation.projects.part_amount": "L'importo non può essere negativo.",
  "errors.validation.projects.part_over_budget":
    "Le quote assegnate alle parti superano il budget approvato del progetto. Riduci questa quota o un'altra, oppure chiedi una nuova versione del budget.",
  "errors.validation.projects.xdep_same": "La milestone è di questo progetto: usa le dipendenze del piano.",
  "errors.validation.projects.xdep_item": "La voce non è di questo progetto.",
  "errors.validation.projects.xdep_need": "Indica la data che serve oppure la voce che dipende.",
  "errors.validation.projects.xdep_exists": "Questa dipendenza c'è già.",
  "errors.validation.projects.contract_supplier": "Il contratto è di un altro fornitore.",
  "errors.validation.projects.tolerance_days": "La tolleranza va da 0 a 365 giorni lavorativi.",
  "errors.validation.projects.tolerance_budget": "La tolleranza sul budget va da 0 a 100%.",
  "errors.validation.projects.baseline_exists":
    "Date e stime di {key} sono fissate dalla baseline {number}: per cambiarle serve una change request, che approvata diventa la baseline successiva.",
  "errors.validation.projects.baseline_empty":
    "Il piano è vuoto: aggiungi almeno una voce prima di fissare la baseline.",
  "errors.validation.projects.baseline_missing":
    "Il piano non ha ancora una baseline: fissala prima di chiedere una variazione.",
  "errors.validation.projects.cr_no_policy":
    "Nessuna regola dice chi approva le change request: impostala in «Chi approva».",
  "errors.validation.projects.cr_open": "Il progetto ha già una change request aperta.",
  "errors.validation.projects.claim_empty": "Indica la percentuale raggiunta o l'importo del SAL.",
  "errors.validation.projects.claim_pending": "C'è già un SAL da accettare: aspetta la decisione del PM.",
  "errors.validation.projects.claim_backwards":
    "La percentuale è complessiva e non può scendere sotto l'ultimo SAL accettato ({percent}%).",
  "errors.validation.projects.claim_status": "Si decide solo un SAL dichiarato e non ancora deciso.",
  "errors.validation.projects.deliverable_status": "Il deliverable non è nello stato giusto per questa azione.",
  "errors.validation.projects.not_supplier":
    "SAL e deliverable valgono solo per i work package affidati a un fornitore.",
  "errors.validation.projects.not_work_package": "SAL e deliverable stanno su un work package.",
  "errors.validation.projects.reason_required": "Scrivi il motivo: il fornitore lo legge.",
  "errors.validation.projects.cr_status": "La change request non è più da inviare.",
  "errors.validation.projects.cr_withdraw": "Si ritira solo una change request da inviare o in approvazione.",
  "errors.validation.projects.manager_type": "Il responsabile si cambia solo su progetti e programmi.",
  "errors.validation.projects.sheet_type": "La scheda di progetto si scrive su un progetto.",
  "errors.validation.projects.manager_required": "Il responsabile è obbligatorio: indica una persona.",
  "errors.validation.work.epic_agile_only": "L'epic serve solo ai work package agili.",
  "errors.validation.work.wp_no_team": "Il work package non ha un team responsabile.",

  "errors.validation.work.timesheet_no_defer": "Il timesheet si approva o si respinge: non si rimanda.",

  // Errori delle valutazioni sul progetto e sul work package (docs/development/project-assessments.md).
  "errors.validation.wait_not_late": "Questa attesa non è in ritardo: il sollecito si manda solo dopo il termine.",
  "errors.validation.wait_nobody": "Nessuno può ricevere il sollecito: assegna prima una persona o un gruppo.",
  "errors.validation.reviews.scope_mismatch":
    "Il tipo «{name}» non si apre qui: guarda il suo ambito (richiesta e impatto, oppure progetto e work package).",
  "errors.validation.reviews.wp_not_of_project": "Il work package non è di questo progetto.",
} satisfies Source;
