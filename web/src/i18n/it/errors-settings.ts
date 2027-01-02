import type { Source } from "../types";

export default {
  // Errori della modifica dell'applicazione e dei tipi di dati.
  "errors.validation.architecture.data_kind":
    "«{value}» non è un tipo di dati previsto: scegli tra personali, particolari, giudiziari, finanziari, credenziali, nessuno.",
  "errors.validation.architecture.data_none_alone": "«Nessuno di questi» non va insieme agli altri tipi di dati.",
  "errors.validation.architecture.data_company_only":
    "«Solo dati aziendali» precisa i dati finanziari o le credenziali: scegline almeno uno.",
  "errors.validation.architecture.name_ambiguous":
    "Più applicazioni si chiamano «{name}»: indica il codice nella riga.",

  // Messaggi di validazione del primo avvio guidato: modelli e ripristino dei processi di partenza.
  "errors.validation.setup.model_unavailable": "Questo modello non è ancora disponibile.",
  "errors.validation.setup.nothing_to_restore": "Il processo è già quello di partenza: non c'è niente da ripristinare.",
  "errors.validation.setup.restore_invalid":
    "Il processo di partenza non è compatibile con i dati attuali: correggi prima i riferimenti mancanti.",
  "errors.validation.setup.step_invalid": "Questo passo non si può mettere da parte.",
  "errors.validation.setup.copy_not_empty":
    "La copia si fa solo in un'organizzazione nuova: qui ci sono gi\u00e0 persone, lavoro o budget.",
  "errors.validation.setup.start_invalid": "Scegli come volete lavorare.",

  "errors.validation.org_notices.event": "Scegli quando deve partire l'avviso.",
  "errors.validation.org_notices.stage_required": "Scegli la fase in cui deve partire l'avviso.",
  "errors.validation.org_notices.stage_unknown": "Il processo non ha la fase «{stage}»: scegli una fase del processo.",
  "errors.validation.org_notices.no_recipients":
    "Scegli almeno una persona, un gruppo, un ruolo o un organo da avvisare.",
  "errors.validation.org_notices.too_many": "Troppi destinatari: al massimo {max}. Usa un gruppo.",
  "errors.validation.org_notices.recipient_kind": "Il tipo di destinatario non è valido.",
  "errors.validation.org_notices.recipient_unknown": "Uno dei destinatari non esiste più: scegline un altro.",

  // Errori di validazione dei campi calcolati (engine/fields_computed.go).
  "errors.validation.fields.computed_readonly":
    "Un campo calcolato non si scrive a mano: si ricava dagli altri campi. Per cambiarlo si forza il valore, scrivendo il motivo.",
  "errors.validation.fields.override_reason_required": "Per forzare il valore serve scrivere il motivo.",
  "errors.validation.fields.override_value":
    "Il valore forzato non è valido: scegli uno dei valori del campo, o un numero per una percentuale.",
  "errors.validation.fields.formula_required": "Un campo calcolato ha bisogno di una formula.",
  "errors.validation.fields.formula_kind": "Il calcolo è una tabella a due entrate o una percentuale.",
  "errors.validation.fields.formula_field": "Un campo citato nella formula non esiste.",
  "errors.validation.fields.formula_enum": "Righe e colonne devono essere campi a elenco con un solo valore.",
  "errors.validation.fields.formula_numeric": "Il campo scelto non è numerico.",
  "errors.validation.fields.formula_options": "Indica i valori possibili del risultato.",
  "errors.validation.fields.formula_cell":
    "La tabella cita una riga o una colonna che non esiste più: riapri la tabella e correggila.",
  "errors.validation.fields.formula_cell_value":
    "Una casella della tabella ha un valore che non è tra i valori possibili del risultato.",
  "errors.validation.fields.formula_rate": "Indica la percentuale oppure il campo che la contiene, non tutti e due.",
  "errors.validation.fields.formula_cycle": "La formula crea un giro: un campo finirebbe per dipendere da se stesso.",

  // Errori delle chiavi con prefisso per tipo (engine/keys.go): i prefissi non sono chiavi di spazio.
  "errors.validation.space_key_reserved":
    "La chiave {key} è riservata: è il prefisso delle chiavi di un tipo di elemento (es. WP-3, TC-12). Scegline un'altra.",

  // Errori del registro delle entità e dei modelli delle notifiche (internal/modules/risk).
  // Errori
  "errors.validation.risk.entity_parent_self": "Un'entità non può essere madre di sé stessa.",
  "errors.validation.risk.entity_excluded_before_included": "La data di esclusione è prima di quella di inclusione.",
  "errors.validation.risk.notification_no_template":
    "Questo schema non ha un modello di notifica (DORA, NIS2 o notifiche volontarie).",
  "errors.validation.risk.voluntary_mandatory": "L'incidente va già notificato per obbligo secondo questo regime.",
  "errors.validation.risk.voluntary_regime_inactive": "Il regime DORA non è attivo in questa organizzazione.",

  // Messaggi degli errori di validazione specifici dei moduli finanza, rischi, conformità, requisiti,
  // valutazioni, governance, portafoglio, pianificazione, domanda e approvazioni. Il code arriva dal server
  // (engine.InvalidCode / InvalidParams); in italiano si mostra il dettaglio del server, qui c'è il testo per
  // la lingua inglese e per i code. I segnaposto {nome} sono i parametri del server.
  "errors.validation.approval.body_not_configured":
    "Nessun organo «{body}» configurato: crealo in «Organi e sedute», oppure cambia chi approva in «Chi approva».",
  "errors.validation.approval.engine_unavailable": "Il motore delle approvazioni non è disponibile.",
  "errors.validation.approval.no_approver": "Nessun approvatore per «{label}».",
  "errors.validation.approval.no_approvers_for_case": "La politica «{policy}» non prevede approvatori per questo caso.",
  "errors.validation.approval.no_matching_rule": "Nessuna regola della politica si applica a questa richiesta.",
  "errors.validation.approval.no_policy_for_stage": "Nessuna politica di approvazione per la fase «{stage}».",
  "errors.validation.approval.no_rule_for_amount":
    "Nessuna regola della politica «{policy}» si applica a questo importo.",
  "errors.validation.demand.currency_code": "La valuta va indicata con il codice ISO 4217 di tre lettere maiuscole.",
  "errors.validation.demand.estimate_range": "Il massimo è minore del minimo.",
  "errors.validation.demand.request_unit":
    "Scegli una società, una divisione o un reparto attivo in cui puoi modificare.",
  "errors.validation.demand.period_both": "Indica sia il trimestre d'inizio sia quello di fine.",
  "errors.validation.demand.period_format": "Trimestre non valido.",
  "errors.validation.demand.period_range": "Il trimestre di fine viene prima di quello d'inizio.",
  "errors.validation.demand.period_from_plan":
    "Le date della richiesta vengono dal piano degli impatti: si spostano dal piano.",
  "errors.validation.finance.allocation_negative": "Il budget di «{label}» non può andare sotto zero.",
  "errors.validation.finance.approved_exceeded":
    "«{label}» ha già {approved} approvati a richieste e progetti: ne mancherebbero {missing}.",
  "errors.validation.finance.over_threshold":
    "A budget assegnato si tolgono al massimo {threshold} per volta. Per spostare di più usa «Porta qui altri soldi» nell'area che li riceve: decide chi approva gli spostamenti.",
  "errors.validation.finance.budget_area_all_divided":
    "«{label}» ha già diviso tutto il suo budget tra i suoi reparti. Per {budget} scegli il reparto che paga, oppure lascia qualcosa non diviso.",
  "errors.validation.finance.fund_in_use":
    "Il fondo non si può togliere: ha già dato o promesso dei soldi, oppure una campagna aperta lo mette in gara.",
  "errors.validation.finance.release_periods_max": "Al massimo {max} periodi in un anno.",
  "errors.validation.finance.release_period_dates": "Ogni periodo ha un giorno di inizio e uno di fine.",
  "errors.validation.finance.release_period_order": "Un periodo non può finire prima di cominciare.",
  "errors.validation.finance.release_period_outside": "I periodi stanno dentro l'esercizio {year}.",
  "errors.validation.finance.release_period_same": "Due periodi cominciano lo stesso giorno.",
  "errors.validation.finance.year_in_use":
    "Una parte dei soldi dell'anno è già approvata o spostata: la divisione non si rifà. Sposta gli importi da un'area all'altra.",
  "errors.validation.finance.promise_decided": "Questi soldi sono già stati confermati o tolti: ricarica la pagina.",
  "errors.validation.finance.promise_no_year": "L'anno di questi soldi non è ancora aperto, oppure è già chiuso.",
  "errors.validation.finance.promise_payer_mismatch":
    "Il budget approvato per quest'anno usa un altro stanziamento. Prima di confermare la promessa, fai approvare una revisione con lo stesso stanziamento della promessa.",
  "errors.validation.finance.promise_no_money":
    "«{payer}» non ha abbastanza soldi liberi per confermare: aumentalo, oppure togli la promessa.",
  "errors.validation.finance.installment_released": "Una rata già sbloccata non si cambia.",
  "errors.validation.finance.installments_uneven":
    "Le rate insieme devono fare {assigned}: correggile prima di sbloccare.",
  "errors.validation.finance.installment_not_next": "Le rate si sbloccano una dopo l'altra: ricarica la pagina.",
  "errors.validation.finance.order_not_found": "Questo ordine non c'è più.",
  "errors.validation.finance.order_closed": "L'ordine è chiuso: riaprilo prima di registrare altre fatture.",
  "errors.validation.finance.order_only_invoices": "Solo una fattura o una spesa può scalare un ordine.",
  "errors.validation.finance.order_has_invoices":
    "Questo ordine ha già delle fatture: il lavoro che paga non si cambia.",
  "errors.validation.finance.cost_from_hours": "Questo costo viene dalle ore: si cambia dalle ore.",
  "errors.validation.finance.amount_not_positive": "L'importo deve essere positivo.",
  "errors.validation.approval.no_conditions":
    "Questa approvazione non si può condizionare: approva, oppure respingi e scrivi perché.",
  "errors.validation.finance.base_currency_no_rate": "La valuta base non ha un cambio.",
  "errors.validation.finance.budget_already_approved": "Il budget è già approvato: crea una revisione.",
  "errors.validation.finance.ask_no_area": "Scegli prima l'area da cui vengono i soldi.",
  "errors.validation.finance.ask_not_needed": "I soldi ci sono, oppure sono già stati chiesti.",
  "errors.validation.finance.budget_exceeds_allocation":
    "«{label}» non ha abbastanza soldi: servono {budget}, ne ha liberi {available} su {allocated}.",
  "errors.validation.finance.budget_needs_allocation":
    "Scegli quale area paga prima di inviare il budget: «{label}» ha dei soldi in questo esercizio.",
  "errors.validation.finance.budget_no_approved": "Non c'è un budget approvato da rivedere.",
  "errors.validation.finance.budget_no_lines": "La versione non ha righe.",
  "errors.validation.finance.budget_only_draft_editable":
    "Si modificano solo le versioni in bozza: quelle approvate si rivedono con una nuova versione.",
  "errors.validation.finance.budget_waits_campaign":
    "I budget dell'anno vanno in approvazione dopo la chiusura della campagna «{campaign}»: intanto restano in bozza.",
  "errors.validation.finance.budget_in_campaign":
    "Questo budget si approva insieme alle altre richieste della campagna «{campaign}»: aspetta quella decisione.",
  "errors.validation.finance.campaign_no_budget": "Il suo budget non è ancora scritto.",
  "errors.validation.finance.campaign_over":
    "Il suo budget, già in approvazione, chiede più di quanto deciso: aspetta la sua firma.",
  "errors.validation.finance.campaign_other_payer":
    "Il suo budget non lo paga il fondo della campagna: si firma per conto suo.",
  "errors.validation.finance.budget_pending_transfers":
    "Ci sono spostamenti in attesa su questo budget: decidili prima di rivederlo.",
  "errors.validation.finance.budget_too_many_lines": "Una versione può avere al massimo 500 righe.",
  "errors.validation.finance.carry_needs_approval":
    "Il riporto di {amount} al periodo successivo richiede la tua approvazione esplicita.",
  "errors.validation.finance.children_exceed":
    "I reparti sotto «{label}» riceverebbero {children}, più del suo budget di {amount}.",
  "errors.validation.finance.committed_floor":
    "{amount} sono già approvati o spesi: il budget non può scendere sotto questa cifra.",
  "errors.validation.finance.cost_category_inactive": "Questa categoria di costo non è più attiva.",
  "errors.validation.finance.csv_changed_preview":
    "Il file è diverso da quello visto nell'anteprima: rifai l'anteprima.",
  "errors.validation.finance.csv_empty": "Il file è vuoto.",
  "errors.validation.finance.csv_header_unreadable": "L'intestazione del file non si legge.",
  "errors.validation.finance.csv_no_rows": "Il file non ha righe.",
  "errors.validation.finance.csv_row_error": "Riga {row}: {detail}",
  "errors.validation.finance.csv_row_unreadable": "La riga {row} del file non si legge.",
  "errors.validation.finance.csv_rows_with_errors":
    "Ci sono {n} righe con errori: correggi il file e rifai l'anteprima.",
  "errors.validation.finance.csv_too_many_rows": "Il file può avere al massimo {max} righe.",
  "errors.validation.finance.sheet_unreadable": "Il foglio non si legge: salvalo di nuovo come .xlsx o come CSV.",
  "errors.finance.sheet_too_large": "Il foglio supera 20 MB: importalo in più volte.",
  "errors.validation.finance.csv_unreadable": "Il file è vuoto o non si legge come CSV.",
  "errors.validation.finance.date_not_future": "La data non può essere futura.",
  "errors.validation.finance.end_before_start": "La fine deve seguire l'inizio.",
  "errors.validation.finance.envelope_multi_period":
    "L'esercizio ha più periodi: cambia il budget di ogni periodo (insieme fanno {sum}).",
  "errors.validation.finance.ev_baseline_invalid":
    "La baseline deve essere una versione approvata del budget del progetto.",
  "errors.validation.finance.ev_disabled": "L'earned value non è attivo per questo progetto.",
  "errors.validation.finance.exchange_rate_missing": "Manca il cambio ({detail}): inseriscilo.",
  "errors.validation.finance.fiscal_year_closed": "L'esercizio è chiuso.",
  "errors.validation.finance.free_allocation_off":
    "Dividere il budget tra i reparti è riservato alla finanza: chiedi a chi se ne occupa.",
  "errors.validation.finance.granularity_has_allocations":
    "Le aree hanno già dei soldi in questo esercizio: la suddivisione in periodi non si cambia più.",
  "errors.validation.finance.granularity_ceiling_set":
    "Il budget dell'anno è già registrato: la suddivisione in periodi non si cambia più.",
  "errors.validation.finance.hourly_not_positive": "La tariffa oraria deve essere positiva.",
  "errors.validation.finance.import_file_changed": "Il file è diverso da quello provato: rifai la prova.",
  "errors.validation.finance.import_not_preview": "Questa esecuzione non è un'anteprima da confermare.",
  "errors.validation.finance.import_rows_with_errors": "{n} righe hanno errori: correggile o conferma ignorandole.",
  "errors.validation.finance.import_period_closed":
    "Dei costi importati cadono in un periodo già chiuso ({periods}): riapri il periodo prima di annullare l'importazione.",
  "errors.validation.finance.import_undo_only_completed": "Si annullano solo gli import completati.",
  "errors.validation.finance.item_not_allocatable": "Il budget di una richiesta o di un progetto non si divide ancora.",
  "errors.validation.finance.mapping_column_missing": "Nel file manca la colonna «{column}».",
  "errors.validation.finance.mapping_column_twice": "Il campo «{field}» è collegato a due colonne.",
  "errors.validation.finance.mapping_delimiter": "Il separatore deve essere un solo carattere.",
  "errors.validation.finance.mapping_no_columns": "Collega almeno una colonna del file.",
  "errors.validation.finance.mode_no_previous_period": "Non c'è un periodo precedente da cui ripartire.",
  "errors.validation.finance.next_period_closed": "Il periodo successivo è già chiuso o in chiusura.",
  "errors.validation.finance.next_period_has_allocations":
    "Nel periodo successivo le aree hanno già dei soldi: la chiusura non si annulla più.",
  "errors.validation.finance.no_closing_to_undo": "Nessuna chiusura da annullare.",
  "errors.validation.finance.node_has_allocated":
    "Qui ci sono ancora {amount}: porta l'importo a zero e salva, poi si può togliere.",
  "errors.validation.finance.node_has_budgets": "Ci sono richieste o progetti che usano questi soldi.",
  "errors.validation.finance.node_has_children": "Archivia prima le aree sotto: sono {n}.",
  "errors.validation.finance.percent_over_100": "Le percentuali sommano {sum}%: al massimo 100%.",
  "errors.validation.finance.period_closed": "Il periodo è chiuso.",
  "errors.validation.finance.period_closing_finance_only":
    "Il periodo è in chiusura: i budget li cambia solo la finanza.",
  "errors.validation.finance.period_must_be_open_or_closing": "Il periodo deve essere aperto o in chiusura.",
  "errors.validation.finance.period_not_closed": "Il periodo non è chiuso.",
  "errors.validation.finance.period_not_planning": "Il periodo non è in pianificazione.",
  "errors.validation.finance.period_only_open_to_closing": "Solo un periodo aperto passa in chiusura.",
  "errors.validation.finance.period_outside_year": "Il periodo è fuori dall'esercizio.",
  "errors.validation.finance.next_period_missing":
    "Ci sono soldi da passare al periodo dopo, ma il periodo dopo non c'è: crealo prima di chiudere.",
  "errors.validation.finance.ranking_none": "Nessuna richiesta in graduatoria per queste unità.",
  "errors.validation.finance.exchange_rate_in_use":
    "Il cambio è già usato da costi registrati: non si toglie. Per correggerlo salva un valore nuovo per lo stesso giorno.",
  "errors.validation.finance.rate_in_use": "La tariffa è usata da voci non calcolate dalle ore.",
  "errors.validation.finance.rate_not_positive": "Il cambio deve essere positivo.",
  "errors.validation.finance.rate_overlap":
    "La validità si sovrappone a un'altra tariffa dello stesso soggetto: chiudi prima quella.",
  "errors.validation.finance.reserve_exceeded":
    "A «{label}» mancano {excess}: ha {allocated} e ne darebbe {split}. Riduci un'altra area oppure chiedi altri soldi.",
  "errors.validation.finance.root_not_archivable": "La radice non si archivia.",
  "errors.validation.finance.target_not_child": "Uno dei destinatari non sta direttamente sotto questa unità.",
  "errors.validation.finance.target_percent_missing": "«{label}»: manca la percentuale.",
  "errors.validation.finance.target_ranking_between_units":
    "«{label}»: le richieste in graduatoria si ripartiscono tra unità.",
  "errors.validation.finance.target_repeated": "Un destinatario è ripetuto.",
  "errors.validation.finance.target_unit_or_item": "Ogni destinatario è un'unità oppure un elemento.",
  "errors.validation.finance.targets_none": "Indica almeno un'area a cui dare i soldi.",
  "errors.validation.finance.targets_too_many": "Al massimo 300 destinatari per volta.",
  "errors.validation.finance.threshold_not_positive":
    "La soglia deve essere positiva: per toglierla usa l'azione apposita.",
  "errors.validation.finance.transfer_available":
    "«{label}» può dare al massimo {amount}: il resto è già diviso, approvato o in attesa.",
  "errors.validation.finance.transfer_insufficient":
    "Disponibilità insufficiente sulla riga di partenza ({available}).",
  "errors.validation.finance.transfer_line_same": "La riga di destinazione deve essere diversa da quella di partenza.",
  "errors.validation.finance.transfer_lines_same_year": "Le righe devono essere dello stesso esercizio.",
  "errors.validation.finance.transfer_no_approver": "Nessuno può decidere questo spostamento: chiedilo alla finanza.",
  "errors.validation.finance.transfer_no_common_node": "Non c'è un'unità che le comprende entrambe.",
  "errors.validation.finance.transfer_node_same": "Scegli due aree diverse.",
  "errors.validation.finance.transfer_nodes_not_visible":
    "Puoi spostare soldi solo tra le aree che vedi: per le altre chiedi alla finanza.",
  "errors.validation.finance.transfer_nodes_same_period": "Le due aree devono essere nello stesso periodo.",
  "errors.validation.finance.transfer_only_approved_lines":
    "Si trasferisce solo tra righe di budget approvati correnti.",
  "errors.validation.finance.unit_archived": "L'unità è archiviata.",
  "errors.validation.finance.unit_has_children": "Archivia prima le unità che stanno sotto: sono {n}.",
  "errors.validation.finance.unit_is_supplier":
    "Un fornitore si gestisce nella sua scheda, in Configurazione → Fornitori: qui non si modifica né si sposta.",
  "errors.validation.finance.org_own_access":
    "Questa modifica darebbe a te più accessi di quelli che hai: la può fare solo chi amministra l'organizzazione.",
  "errors.validation.finance.unit_move_into_self":
    "Un'unità non può essere spostata sotto sé stessa o sotto una delle sue unità.",
  "errors.validation.finance.unit_not_under": "L'unità non sta sotto «{label}» nell'organizzazione.",
  "errors.validation.finance.valid_range_inverted": "La fine della validità precede l'inizio.",
  "errors.validation.finance.version_superseded": "La versione è stata sostituita.",
  "errors.validation.finance.year_overlap": "L'esercizio si sovrappone a un altro.",
  "errors.validation.governance.agenda_closed": "La seduta è {status}: l'ordine del giorno è chiuso.",
  "errors.validation.governance.agenda_item_absent": "{key} non è all'ordine del giorno.",
  "errors.validation.governance.agenda_item_missing": "{key} non è all'ordine del giorno o è già stato deciso.",
  "errors.validation.governance.agenda_item_present": "{key} è già all'ordine del giorno.",
  "errors.validation.governance.agenda_minuted": "La seduta è verbalizzata: l'ordine del giorno non cambia più.",
  "errors.validation.governance.attendance_locked": "La seduta è {status}: le presenze non si cambiano più.",
  "errors.validation.governance.attendee_not_member": "Il membro non fa parte dell'organo.",
  "errors.validation.governance.body_archived": "L'organo è archiviato.",
  "errors.validation.governance.datetime_invalid":
    "Data e ora non valide: usa il formato RFC 3339 (es. 2027-01-12T15:00:00+01:00).",
  "errors.validation.governance.decisions_after": "Le decisioni si registrano a seduta svolta (ora è {status}).",
  "errors.validation.governance.link_https": "Il collegamento deve iniziare con https://.",
  "errors.validation.governance.meeting_status_locked": "La seduta è {status}: data e luogo non si cambiano più.",
  "errors.validation.governance.minutes_after_meeting": "Il verbale si scrive a seduta svolta.",
  "errors.validation.governance.minutes_already_approved": "Il verbale è già approvato.",
  "errors.validation.governance.minutes_approve_after": "Il verbale si approva a seduta svolta.",
  "errors.validation.governance.minutes_approved_locked": "Il verbale è approvato e non si può modificare.",
  "errors.validation.governance.minutes_via_approval": "La seduta diventa verbalizzata approvando il verbale.",
  "errors.validation.governance.quorum_min": "Il quorum è almeno 1.",
  "errors.validation.governance.quorum_missing":
    "Quorum non raggiunto: presenti {present} votanti su {required} richiesti.",
  "errors.validation.governance.text_too_long": "Il testo è troppo lungo.",
  "errors.validation.grc.catalog_items_too_many": "Al massimo 5000 voci per catalogo.",
  "errors.validation.grc.catalog_no_requirements":
    "Il catalogo non ha requisiti da valutare: aggiungili prima di pubblicare.",
  "errors.validation.grc.catalog_text_too_long": "La descrizione, l'editore o la giurisdizione sono troppo lunghi.",
  "errors.validation.grc.collectors_too_many": "Al massimo 20 raccolte automatiche.",
  "errors.validation.grc.csv_empty": "Il CSV è vuoto.",
  "errors.validation.grc.effectiveness_note": "Spiega perché l'efficacia non è piena.",
  "errors.validation.grc.evidence_no_attachments": "Allega almeno un file prima di validare.",
  "errors.validation.grc.evidence_only_draft": "Si valida solo un'evidenza in bozza.",
  "errors.validation.grc.framework_disabled": "La normativa «{framework}» non è abilitata.",
  "errors.validation.grc.framework_unpublished": "La normativa «{framework}» non ha una versione pubblicata.",
  "errors.validation.grc.item_has_children": "{ref} ha voci figlie: toglile prima.",
  "errors.validation.grc.item_is_group": "{ref} raggruppa altre voci: collega le voci sotto.",
  "errors.validation.grc.item_kind_invalid": "Tipo di voce non ammesso: scegli tra {kinds}.",
  "errors.validation.grc.item_parent_order": "Il padre «{parent}» di {ref} deve comparire prima.",
  "errors.validation.grc.item_ref_invalid":
    "Il riferimento «{ref}» non è valido (da 1 a 64 caratteri, non comincia con «:»).",
  "errors.validation.grc.item_ref_repeated": "Il riferimento «{ref}» è ripetuto.",
  "errors.validation.grc.item_summary_too_long": "La sintesi di {ref} è troppo lunga (massimo 2000 caratteri).",
  "errors.validation.grc.item_title_required": "Il titolo è obbligatorio per {ref} (massimo 300 caratteri).",
  "errors.validation.grc.key_repeated": "La chiave «{key}» è ripetuta.",
  "errors.validation.grc.link_needs_url": "Per un link serve l'indirizzo.",
  "errors.validation.grc.links_too_many": "Al massimo 50 collegamenti.",
  "errors.validation.grc.mapping_self": "Un requisito non può corrispondere a sé stesso.",
  "errors.validation.grc.module_not_configured":
    "Il modulo della conformità non è configurato in questa organizzazione.",
  "errors.validation.grc.no_draft": "Nessuna bozza da pubblicare.",
  "errors.validation.grc.no_published_for": "{key} non ha una versione pubblicata.",
  "errors.validation.grc.no_published_version": "Nessuna versione pubblicata da cui partire.",
  "errors.validation.grc.not_applicable_reason": "Motiva la non applicabilità.",
  "errors.validation.grc.open_draft_first": "Apri prima una nuova versione in bozza.",
  "errors.validation.grc.oscal_no_catalog": "Il file non contiene un catalogo OSCAL (oggetto «catalog»).",
  "errors.validation.grc.refs_missing": "Riferimenti inesistenti in {framework}: {refs}.",
  "errors.validation.grc.requirements_too_many": "Al massimo 500 requisiti per controllo.",
  "errors.validation.grc.rule_scope":
    "La regola {key} si applica ai requisiti di una normativa oppure a dei controlli.",
  "errors.validation.grc.scope_repeated": "Il perimetro {name} è ripetuto.",
  "errors.validation.grc.source_too_long": "La fonte è troppo lunga.",
  "errors.validation.grc.system_catalog_readonly": "Il catalogo di sistema {key} non si modifica: importane una copia.",
  "errors.validation.grc.target_not_application": "{key} non è un'applicazione.",
  "errors.validation.grc.target_not_process": "{key} non è un processo (tipi ammessi: {types}).",
  "errors.validation.grc.text_too_long": "Il testo è troppo lungo.",
  "errors.validation.grc.too_many_decisions": "Troppe decisioni in un colpo solo.",
  "errors.validation.grc.valid_until_before_start": "La scadenza deve venire dopo l'inizio della validità.",
  "errors.validation.grc.valid_until_past": "La scadenza è già passata.",
  "errors.validation.grc.version_already_published":
    "La versione «{version}» di {key} è già pubblicata: indica un numero di versione nuovo.",
  "errors.validation.grc.version_text_too_long": "La fonte, la nota di licenza o le note sono troppo lunghe.",
  "errors.validation.planning.dependency_cycle": "Le dipendenze tra gli impatti formano un ciclo ({key}).",
  "errors.validation.planning.duration_too_long": "Durata eccessiva (massimo 5 anni).",
  "errors.validation.planning.end_before_start": "La fine è prima dell'inizio.",
  "errors.validation.policy.rule_no_step": "Regola {rule}: serve almeno un passo di approvazione.",
  "errors.validation.policy.step_approver_kind":
    "Regola {rule}, passo {step}: ogni approvatore è un ruolo, un organo o un membro.",
  "errors.validation.policy.step_no_approvers": "Regola {rule}, passo {step}: mancano gli approvatori.",
  "errors.validation.portfolio.not_in_scope": "La richiesta non è tra quelle dell'area e del periodo scelti.",
  "errors.validation.portfolio.not_ranked": "La richiesta non è in graduatoria (fase {stage}).",
  "errors.validation.portfolio.position_first_available":
    "Gli obblighi normativi restano in testa: la prima posizione disponibile è {first}.",
  "errors.validation.portfolio.position_mandatory_top":
    "Gli obblighi normativi restano in testa: scegli una posizione tra 1 e {max}.",
  "errors.validation.portfolio.scorecard_new_version":
    "Nel frattempo è stata pubblicata la versione {version} della scorecard: ricarica e rivaluta.",
  "errors.validation.portfolio.scorecard_no_criteria": "La scorecard non ha criteri.",
  "errors.validation.portfolio.scorecard_unpublished": "Nessuna scorecard pubblicata per questo tipo di richiesta.",
  "errors.validation.portfolio.vote_not_level": "Il voto per «{name}» non è un livello della scala ({min}-{max}).",
  "errors.validation.problems.no_application": "La vulnerabilità non ha un'applicazione.",
  "errors.validation.requirements.accept_first": "Il requisito va prima accettato.",
  "errors.validation.requirements.attachments_not_of_requirement": "Gli allegati devono essere del requisito.",
  "errors.validation.requirements.baseline_element": "Le baseline si applicano a richieste e impatti.",
  "errors.validation.requirements.catalog_unpublished": "Il catalogo {catalog} non ha una versione pubblicata.",
  "errors.validation.requirements.cell_already": "La cella è già {status}.",
  "errors.validation.requirements.cell_not_ready": "Si verifica una cella pronta per la verifica (ora è {status}).",
  "errors.validation.requirements.compensating_too_long": "Le misure compensative sono troppo lunghe.",
  "errors.validation.requirements.condition_error": "Condizione non valida: {detail}",
  "errors.validation.requirements.element_kind": "I requisiti si creano su richieste e impatti.",
  "errors.validation.requirements.evidence_too_many": "Al massimo 20 link e 20 allegati per verifica.",
  "errors.validation.requirements.exception_rule_thresholds":
    "Regola {rule}: per le deroghe valgono solo le soglie risk_lte e risk_gt.",
  "errors.validation.requirements.expires_future": "La scadenza deve essere futura.",
  "errors.validation.requirements.impact_already": "{impact} è già {status} o ha una deroga in corso.",
  "errors.validation.requirements.impact_not_of_request": "L'impatto non è di questa richiesta.",
  "errors.validation.requirements.matrix_element": "La matrice dei requisiti è della richiesta o dell'impatto.",
  "errors.validation.requirements.missing": "Mancano delle verifiche: {detail}",
  "errors.validation.requirements.no_impact_in_request": "L'applicazione non ha un impatto nella richiesta {request}.",
  "errors.validation.requirements.no_waiver_policy":
    "Nessuna politica di approvazione delle deroghe attiva: configurala in Configurazione → Requisiti.",
  "errors.validation.requirements.not_for_impact": "Il requisito non si applica a questo impatto.",
  "errors.validation.requirements.process_no_stage":
    "Il processo delle deroghe non ha una fase per lo stadio «{stage}».",
  "errors.validation.requirements.process_no_waiver_stage":
    "Il processo delle deroghe non ha una fase per l'invio: chiedi a chi configura i processi di aggiungerla.",
  "errors.validation.requirements.risk_level_gone":
    "Il livello di rischio «{level}» non è più configurato: aggiornalo.",
  "errors.validation.requirements.risk_levels_order": "I livelli vanno in ordine di punteggio crescente.",
  "errors.validation.requirements.text_too_long": "Il testo o la categoria sono troppo lunghi.",
  "errors.validation.requirements.scope_fixed": "L'ambito si cambia solo nei requisiti di una richiesta.",
  "errors.validation.requirements.scope_confidential":
    "Il nuovo ambito ha una riservatezza diversa: l'ambito non si cambia.",
  "errors.validation.requirements.scope_cells_worked":
    "Ci sono celle già lavorate ({count}: realizzate, verificate o coperte da deroga) e non si perdono: l'ambito non si restringe.",
  "errors.validation.requirements.scope_duplicate": "C'è già lo stesso requisito di catalogo sul nuovo ambito.",
  "errors.validation.requirements.verification_after_stage":
    "Il criterio di verifica si cambia solo prima della realizzazione.",
  "errors.validation.requirements.verification_error": "Verifica non possibile: {detail}",
  "errors.validation.requirements.waiver_expired":
    "La scadenza della deroga è passata: aggiornala prima di chiedere l'approvazione.",
  "errors.validation.requirements.waiver_max_days": "Una deroga dura al massimo {max} giorni.",
  "errors.validation.requirements.waiver_no_cells": "Nessuna cella del requisito da coprire con una deroga.",
  "errors.validation.requirements.waiver_not_cells": "Alcuni impatti non sono celle del requisito.",
  "errors.validation.requirements.waiver_only_draft": "Si modifica solo una deroga in bozza.",
  "errors.validation.requirements.waivers_not_configured": "Le deroghe non sono configurate in questa organizzazione.",
  "errors.validation.reviews.answer_attachment_invalid": "Allegato non valido.",
  "errors.validation.reviews.answer_attachments_required": "Serve un elenco di allegati.",
  "errors.validation.reviews.answer_choice_required": "Serve una delle scelte.",
  "errors.validation.reviews.answer_choices_required": "Serve un elenco di scelte.",
  "errors.validation.reviews.answer_integer": "Serve un numero intero.",
  "errors.validation.reviews.answer_max": "Il massimo è {max}.",
  "errors.validation.reviews.answer_min": "Il minimo è {min}.",
  "errors.validation.reviews.answer_not_choice": "«{value}» non è una delle scelte.",
  "errors.validation.reviews.answer_number": "Serve un numero.",
  "errors.validation.reviews.answer_range": "Il valore va da {min} a {max}.",
  "errors.validation.reviews.answer_row_choice": "Serve una scelta per riga.",
  "errors.validation.reviews.answer_text_required": "Serve un testo.",
  "errors.validation.reviews.answer_type_unknown": "Tipo di domanda sconosciuto.",
  "errors.validation.reviews.answer_unknown_cell": "Riga o scelta sconosciuta: «{row}», «{column}».",
  "errors.validation.reviews.answer_yesno": "Serve sì o no.",
  "errors.validation.reviews.answers_too_many": "Troppe risposte in un salvataggio.",
  "errors.validation.reviews.attachment_not_uploaded": "Allegato non caricato su questa valutazione.",
  "errors.validation.reviews.closed": "La valutazione è chiusa.",
  "errors.validation.reviews.deciders":
    "Scegli chi decide: il team, il suo responsabile oppure nessuno (vale l'esito calcolato dalle risposte).",
  "errors.validation.reviews.element_kind": "Le valutazioni si aprono su richieste e impatti.",
  "errors.validation.reviews.not_fillable": "La valutazione non si compila in questa fase.",
  "errors.validation.reviews.note_too_long": "La motivazione è troppo lunga.",
  "errors.validation.reviews.outcome_in_review": "L'esito si decide durante l'esame del team.",
  "errors.validation.reviews.team_answers_missing":
    "Prima dell'esito rispondi alle domande che spettano a chi valuta: «{question}».",
  "errors.validation.reviews.outcome_key_invalid": "Chiave non valida: usa minuscole, cifre e «_».",
  "errors.validation.reviews.outcome_needs_prescription": "«{label}» richiede almeno una prescrizione accettata.",
  "errors.validation.reviews.outcome_repeated": "L'esito «{key}» è ripetuto.",
  "errors.validation.reviews.outcome_with_prescriptions":
    "Ci sono prescrizioni accettate: scegli un esito con prescrizioni.",
  "errors.validation.reviews.polarity_invalid": "Polarità non ammessa: scegli positive, conditional o negative.",
  "errors.validation.reviews.prescription_manual_only":
    "Si tolgono solo le prescrizioni aggiunte a mano: quelle proposte si scartano.",
  "errors.validation.reviews.prescriptions_in_review":
    "Le prescrizioni e l'esito si decidono durante l'esame del team.",
  "errors.validation.reviews.prescriptions_pending": "Conferma o scarta le {n} prescrizioni proposte prima dell'esito.",
  "errors.validation.reviews.process_no_final_transition":
    "Il processo della valutazione non ha un passaggio di sistema verso una fase conclusiva da «{state}».",
  "errors.validation.reviews.question_unknown": "Domanda inesistente in questo modello.",
  "errors.validation.reviews.template_unpublished":
    "Il modello di questionario «{template}» non ha una versione pubblicata.",
  "errors.validation.reviews.type_archived": "Il tipo «{name}» è archiviato.",
  "errors.validation.risk.acceptance_max_3y": "Un'accettazione dura al massimo tre anni.",
  "errors.validation.risk.acceptance_pending":
    "L'accettazione è in approvazione: il residuo e il trattamento non si cambiano ora.",
  "errors.validation.risk.acceptance_rule_thresholds":
    "Regola {rule}: per l'accettazione valgono solo le soglie risk_lte e risk_gt.",
  "errors.validation.risk.appetite_range": "La soglia di attenzione è tra 0 e {max}.",
  "errors.validation.risk.band_gap":
    "Le fasce vanno in ordine, senza buchi né sovrapposizioni: la fascia {key} deve iniziare da {start}.",
  "errors.validation.risk.band_last": "L'ultima fascia deve arrivare al punteggio massimo, {max}.",
  "errors.validation.risk.band_name_missing": "La fascia {key} deve avere un nome.",
  "errors.validation.risk.columns_too_many": "Il registro può avere al massimo 80 colonne.",
  "errors.validation.risk.content_before_send": "Scrivi il contenuto inviato prima di registrare l'invio.",
  "errors.validation.risk.contract_end_before_start": "La fine del contratto è prima dell'inizio.",
  "errors.validation.risk.country_code": "Indica il paese con il codice ISO di due lettere (es. IT).",
  "errors.validation.risk.country_code_value":
    "Il paese «{country}» non è valido: usa il codice ISO di due lettere (es. IT, DE).",
  "errors.validation.risk.criterion_error": "Criterio {key}: {detail}",
  "errors.validation.risk.criterion_incomplete": "Il criterio {key} deve avere un nome e una condizione.",
  "errors.validation.risk.currency_code": "Indica la valuta con il codice ISO di tre lettere (es. EUR).",
  "errors.validation.risk.datetime_invalid":
    "Data e ora non valide: usa il formato ISO 8601 (es. 2026-11-24T09:30:00Z).",
  "errors.validation.risk.detected_future": "La rilevazione non può essere nel futuro.",
  "errors.validation.risk.grain":
    "Scegli le righe per contratto (contract), fornitore (provider), entità (entity) o entità e contratto (entity_contract).",
  "errors.validation.risk.incident_link_kind":
    "Un incidente si collega ad applicazioni, asset (servizi) o rischi (non a «{kind}»).",
  "errors.validation.risk.incidents_not_configured": "Gli incidenti non sono configurati in questa organizzazione.",
  "errors.validation.risk.levels_order": "I valori dei livelli vanno da 1 a {n}, in ordine.",
  "errors.validation.risk.link_target_kind":
    "Un rischio si collega ad applicazioni, asset, fornitori ICT, progetti, richieste o controlli (non a «{kind}»).",
  "errors.validation.risk.matrix_levels": "Probabilità da 1 a {likelihood} e impatto da 1 a {impact}.",
  "errors.validation.risk.matrix_levels_in_use":
    "{n} rischi usano livelli che la nuova matrice non ha: rivalutali prima.",
  "errors.validation.risk.matrix_missing": "Nessuna matrice di rischio configurata.",
  "errors.validation.risk.no_acceptance_policy":
    "Nessuna politica di accettazione attiva: configurala in Rischi e incidenti → Configurazione.",
  "errors.validation.risk.not_configured": "I rischi non sono configurati in questa organizzazione.",
  "errors.validation.risk.notification_already_sent": "La notifica è già stata inviata.",
  "errors.validation.risk.notification_sent_locked":
    "La notifica è già stata inviata: il contenuto resta quello inviato.",
  "errors.validation.risk.outcome_rule_error": "Regola dell'esito: {detail}",
  "errors.validation.risk.plan_too_long": "Il piano di trattamento è troppo lungo.",
  "errors.validation.risk.process_no_acceptance_stage":
    "Il processo dei rischi non ha una fase per l'accettazione: chiedi a chi configura i processi di aggiungerla.",
  "errors.validation.risk.process_no_stage": "Il processo dei rischi non ha una fase per lo stadio «{stage}».",
  "errors.validation.risk.providers_not_configured": "I fornitori ICT non sono configurati in questa organizzazione.",
  "errors.validation.risk.reference_channel_too_long": "Il riferimento o il canale sono troppo lunghi.",
  "errors.validation.risk.reference_too_long": "Il riferimento o la descrizione sono troppo lunghi.",
  "errors.validation.risk.residual_first": "Valuta il rischio residuo prima di chiederne l'accettazione.",
  "errors.validation.risk.residual_over_inherent": "Il rischio residuo non può superare quello inerente.",
  "errors.validation.risk.send_already_recorded": "L'invio è già registrato.",
  "errors.validation.risk.sent_future": "L'invio non può essere nel futuro.",
  "errors.validation.risk.stage_term_duration":
    "Tappa {key}: il termine è in ore o giorni, positivo e al massimo 400 giorni.",
  "errors.validation.risk.stage_term_from":
    "Tappa {key}: il termine parte da «detected», «classified» o «stage:<tappa precedente>» (non da «{from}»).",
  "errors.validation.risk.stage_terms_count": "La tappa {key} deve avere da 1 a 4 termini.",
  "errors.validation.risk.stages_too_many": "Al massimo 10 tappe di notifica.",
  "errors.validation.risk.subcontractors_too_many": "Al massimo 50 subappaltatori.",
  "errors.validation.risk.team_no_workspace": "Il team non ha uno spazio di lavoro.",
  "errors.validation.risk.text_too_long": "Il testo è troppo lungo.",
  "errors.validation.risk.timeline_future": "Un evento della timeline non può essere nel futuro.",
  "errors.validation.risk.waive_reason": "Spiega perché la notifica non è dovuta.",
  "errors.validation.default_tab.summary_of_request": "La sintesi è di una richiesta.",
  "errors.validation.default_tab.view360_application": "La vista 360 è di un'applicazione.",
  "errors.validation.projects.cr_budget": "Il nuovo budget non può essere negativo.",
  "errors.validation.finance.approved_amount_not_last":
    "L'importo approvato si indica nell'ultimo passo dell'approvazione.",
  "errors.validation.finance.approved_amount_positive":
    "L'importo approvato deve essere maggiore di zero: per non approvare il budget respingilo.",
  "errors.validation.finance.approved_amount_over":
    "L'importo approvato ({approved}) non può superare quello presentato ({presented}).",
  "errors.validation.finance.budget_over_ceiling":
    "Il budget ({budget}) supera quello dell'anno, {ceiling}: già approvati {approved}, disponibili {available}.",
  "errors.validation.finance.cost_delete_period_closed":
    "La voce cade nel periodo {period}, già chiuso: riapri il periodo prima di eliminarla.",
  "errors.validation.finance.cost_period_closed":
    "La data cade nel periodo {period}, già chiuso: riapri il periodo o usa una data successiva.",

  // Messaggi di validazione dei moduli devsecops, lavoro, architettura, conoscenza, importazione, report e viste: un code per caso, con i segnaposto dei parametri del server.
  "errors.validation.architecture.attr_list_values": "Attributo «{key}»: un elenco ha bisogno dei valori.",
  "errors.validation.architecture.attr_not_number": "{name}: «{value}» non è un numero.",
  "errors.validation.architecture.attr_not_yesno": "{name}: «{value}» non è sì o no.",
  "errors.validation.architecture.attr_values_max": "Attributo «{key}»: al massimo 100 valori.",
  "errors.validation.architecture.attr_yesno_required": "{name}: serve sì o no.",
  "errors.validation.architecture.attrs_too_many": "Al massimo 20 attributi.",
  "errors.validation.architecture.c4_actors_max": "Al massimo 30 attori.",
  "errors.validation.architecture.c4_component_from_asset": "Il diagramma di componenti si genera da un asset logico.",
  "errors.validation.architecture.c4_container_from_app": "Il diagramma di container si genera da un'applicazione.",
  "errors.validation.architecture.c4_hidden_too_many": "Troppi nodi nascosti.",
  "errors.validation.architecture.c4_level_invalid": "Questo livello non vale per {type}.",
  "errors.validation.architecture.c4_root_invalid": "L'elemento non è un'applicazione o un asset logico del grafo.",
  "errors.validation.architecture.c4_generate":
    "I diagrammi C4 si generano da un'applicazione o da un asset logico: scegli l'elemento invece di disegnarlo a mano.",
  "errors.validation.architecture.capability_cycle":
    "Una capability non può stare dentro sé stessa o una sua sotto-capability.",
  "errors.validation.architecture.capability_depth": "Troppi livelli: al massimo {max}.",
  "errors.validation.architecture.capability_parent": "Padre non valido: {detail}",
  "errors.validation.architecture.catalog_too_big": "Catalogo troppo grande.",
  "errors.validation.architecture.csv_row": "Riga {row}: {detail}",
  "errors.validation.architecture.csv_unreadable": "File vuoto o non leggibile: {detail}",
  "errors.validation.architecture.depends_on_self": "Un impatto non può dipendere da sé stesso.",
  "errors.validation.architecture.depends_on_unknown": "«{ref}» non è un impatto di questa richiesta.",
  "errors.validation.architecture.diagram_box_position": "La posizione del riquadro è fuori scala.",
  "errors.validation.architecture.diagram_node_position": "La posizione del nodo è fuori scala.",
  "errors.validation.architecture.diagram_nodes_max": "Al massimo {max} nodi per diagramma.",
  "errors.validation.architecture.diagram_note_position": "La posizione dell'annotazione è fuori scala.",
  "errors.validation.architecture.diagram_notes_max": "Al massimo {max} annotazioni per diagramma.",
  "errors.validation.architecture.diagram_positions_too_many": "Troppe posizioni.",
  "errors.validation.architecture.diagram_relation_types_too_many": "Troppi tipi di relazione.",
  "errors.validation.architecture.graph_node_required": "L'elemento non è un nodo del grafo dell'architettura.",
  "errors.validation.architecture.impact_exists": "La richiesta ha già un impatto su {application}.",
  "errors.validation.architecture.import_too_many_rows": "Troppe righe: al massimo {max} per import.",
  "errors.validation.architecture.integer_invalid": "«{value}» non è un numero intero.",
  "errors.validation.architecture.link_self": "Un elemento non può essere collegato a sé stesso.",
  "errors.validation.architecture.minutes_not_number": "«{value}» non è un numero di minuti.",
  "errors.validation.architecture.ref_ambiguous": "«{ref}» indica più elementi: usa la chiave o il codice.",
  "errors.validation.architecture.relation_attr_unknown": "L'attributo «{key}» non è previsto dal tipo di relazione.",
  "errors.validation.architecture.relation_no_attrs": "Questo tipo di relazione non ha attributi.",
  "errors.validation.architecture.relation_type_archived": "Il tipo di relazione «{name}» è archiviato.",
  "errors.validation.architecture.relation_type_not_allowed":
    "«{name}» non ammette {side} il tipo {type} (ammessi: {allowed}).",
  "errors.validation.architecture.relations_violate_types":
    "{count} relazioni esistenti non rispetterebbero i tipi ammessi.",
  "errors.validation.architecture.technologies_missing": "Una o più tecnologie non esistono.",
  "errors.validation.devsecops.approval_unavailable": "Il motore delle approvazioni non è disponibile.",
  "errors.validation.devsecops.approver_choice": "Approvatore {n}: scegli un membro oppure un ruolo.",
  "errors.validation.devsecops.approvers_too_many": "Al massimo 6 passi di approvazione.",
  "errors.validation.devsecops.change_number_taken": "Il numero {number} è già di un altro change.",
  "errors.validation.devsecops.check_unnamed": "Il controllo {row} non ha un nome.",
  "errors.validation.devsecops.checks_too_many": "Al massimo 200 controlli.",
  "errors.validation.devsecops.dora_period_invalid": "Periodo o ambito non validi.",
  "errors.validation.devsecops.dora_thresholds_ascending": "{metric}: le soglie devono salire da elite a medium.",
  "errors.validation.devsecops.dora_thresholds_descending":
    "{metric}: le soglie devono scendere da elite a medium e restare sopra zero.",
  "errors.validation.devsecops.dora_thresholds_invalid": "{metric}: le soglie non sono valide.",
  "errors.validation.devsecops.escalation_order":
    "I passi vanno in ordine di tempo: il passo {step} non è dopo il precedente.",
  "errors.validation.devsecops.escalation_step_days": "Passo {step}: i giorni vanno da -90 a 365.",
  "errors.validation.devsecops.escalation_step_notify": "Passo {step}: indica chi avvisare.",
  "errors.validation.devsecops.escalation_too_many": "Al massimo 8 passi di escalation.",
  "errors.validation.devsecops.evidence_source":
    "Riga {row}: la sorgente è un controllo della pipeline o la decisione di gate.",
  "errors.validation.devsecops.evidence_too_many": "Al massimo 300 righe.",
  "errors.validation.devsecops.evidence_validity": "Riga {row}: la validità va da 1 a 3650 giorni.",
  "errors.validation.devsecops.closure_decided": "A questa richiesta è già stata data una risposta.",
  "errors.validation.devsecops.exception_closed": "L'eccezione è già conclusa.",
  "errors.validation.devsecops.exception_no_policy":
    "Nessuna politica di approvazione delle eccezioni: configurala in Configurazione → Regole delle vulnerabilità.",
  "errors.validation.devsecops.exception_none_eligible":
    "Nessuna delle vulnerabilità scelte è da correggere o senza una richiesta in corso.",
  "errors.validation.devsecops.exception_valid_secret":
    "Un segreto ancora valido non si accetta come rischio: va revocato, poi tolto dal codice.",
  "errors.validation.devsecops.exception_service_no_app":
    "Le vulnerabilità di un servizio senza applicazione non si possono mettere in eccezione: associa prima il servizio a un'applicazione.",
  "errors.validation.devsecops.exception_too_long": "Un'eccezione dura al massimo {max}.",
  "errors.validation.devsecops.exception_until_past": "La scadenza dell'eccezione deve essere nel futuro.",
  "errors.validation.devsecops.platform_in_use": {
    one: "Ci gira ancora {count} installazione: prima indica dove è andata.",
    other: "Ci girano ancora {count} installazioni: prima indica dove sono andate.",
  },
  "errors.validation.devsecops.action_nothing":
    "Non c'è più niente da correggere in produzione: aggiorna gli altri ambienti.",
  "errors.validation.devsecops.action_closed": "Questa richiesta è già chiusa: ricarica la pagina.",
  "errors.validation.devsecops.action_question": "È una domanda: rispondi a parole.",
  "errors.validation.devsecops.action_until": "Scegli una data futura, dopo quella che c'è già.",
  "errors.validation.devsecops.action_no_time": "Nessuno ha chiesto più tempo.",
  "errors.validation.devsecops.action_no_answer": "Non c'è ancora una risposta da leggere.",
  "errors.validation.devsecops.ask_nobody":
    "Nessuno risponde di questa applicazione: assegnale un team con un referente, poi chiedi.",
  "errors.validation.devsecops.ask_recent": "L'hai già chiesto oggi: si può sollecitare una volta al giorno.",
  "errors.validation.devsecops.ask_closed": "A questa domanda è già stata data una risposta.",
  "errors.validation.devsecops.waiver_only_earlier": "Chi decide può solo anticipare la scadenza chiesta.",
  "errors.validation.devsecops.gate_mode": "La modalità è off, warn o block.",
  "errors.validation.devsecops.gate_ref_scope": "Il gate vale per applicazioni, richieste e change.",
  "errors.validation.devsecops.gate_at": "Data e ora non valide: usa il formato 2026-12-10T21:00:00+01:00.",
  "errors.validation.devsecops.gate_rule_invalid": "Regola {rule}: {detail}",
  "errors.validation.devsecops.gate_rule_level": "Regola {rule}: il livello è block o warn.",
  "errors.validation.devsecops.gate_rules_too_many": "Al massimo {max} regole.",
  "errors.validation.devsecops.hotfix_words_too_many": "Al massimo 20 parole.",
  "errors.validation.devsecops.override_closed": "L'override è già chiuso.",
  "errors.validation.devsecops.override_hours_range": "La durata va da 1 a {max} ore, il massimo dell'ambiente.",
  "errors.validation.devsecops.override_no_approvers":
    "Nessun approvatore degli override: configurali in Configurazione → Gate di rilascio.",
  "errors.validation.devsecops.override_not_allowed": "Per l'ambiente {env} gli override non sono consentiti.",
  "errors.validation.devsecops.override_only_fail": "Si supera solo una decisione con esito fail.",
  "errors.validation.devsecops.override_reason_too_long": "La motivazione è troppo lunga.",
  "errors.validation.devsecops.pipeline_ref_scope": "La pipeline appartiene a un asset logico o a un'applicazione.",
  "errors.validation.devsecops.rule_approver_kind":
    "Regola {rule}, passo {step}: ogni approvatore è un ruolo, un organo o una persona.",
  "errors.validation.devsecops.rule_needs_step": "Regola {rule}: serve almeno un passo di approvazione.",
  "errors.validation.devsecops.rule_score_only":
    "Regola {rule}: valgono solo le soglie sul punteggio (da 1 bassa a 4 critica).",
  "errors.validation.devsecops.rule_step_no_approvers": "Regola {rule}, passo {step}: mancano gli approvatori.",
  "errors.validation.devsecops.runtime_incomplete": "Riga {row}: servono nome e versione del runtime.",
  "errors.validation.devsecops.runtimes_too_many": "Al massimo 500 righe.",
  "errors.validation.devsecops.sbom_invalid": "Il documento SBOM non è valido: {detail}",
  "errors.validation.devsecops.sbom_too_many_components": "Troppi componenti: al massimo {max}.",
  "errors.validation.devsecops.key_service_taken":
    "Il servizio {service} esiste già e non è di questa applicazione. Usa un altro nome, o chiedi al responsabile DevSecOps di associarlo.",
  "errors.validation.devsecops.key_other_app": "La chiave è di un'altra applicazione, non di {application}.",
  "errors.validation.devsecops.keys_limit":
    "Al massimo {max} chiavi valide per applicazione: togline una che non serve più.",
  "errors.validation.devsecops.service_other_app": "Il servizio {service} è associato a un'altra applicazione.",
  "errors.validation.devsecops.vuln_bulk_limit": "Al massimo {max} vulnerabilità per volta.",
  "errors.validation.devsecops.vuln_days_range":
    "I giorni vanno da 1 a 3650 (gravità {severity}, criticità {criticality}).",
  "errors.validation.devsecops.vulns_too_many": "Troppe vulnerabilità in un report: al massimo {max}.",
  "errors.validation.importer.analysis_not_ready": "L'analisi non è ancora pronta.",
  "errors.validation.importer.api_limit": "Al massimo {max} elementi per import.",
  "errors.validation.importer.base_url_invalid": "{detail}",
  "errors.validation.importer.credentials_rejected":
    "{host} ha rifiutato le credenziali (HTTP {status}): controlla token, email e permessi di lettura.",
  "errors.validation.importer.delimiter_single": "Il separatore è un solo carattere.",
  "errors.validation.importer.field_archived": "{source}: il campo «{field}» è archiviato.",
  "errors.validation.importer.field_type_unsupported": "{source}: i campi di tipo {type} non si importano.",
  "errors.validation.importer.file_no_rows": "Il file non ha righe dopo l'intestazione.",
  "errors.validation.importer.file_not_export": "Il file non sembra un export di {system}: manca la colonna Summary.",
  "errors.validation.importer.file_unreadable": "{detail}",
  "errors.validation.importer.import_running": "C'è un import in corso: aspetta che finisca.",
  "errors.validation.importer.jira_email_needed":
    "Per Jira Cloud serve l'email dell'account a cui appartiene il token.",
  "errors.validation.importer.labels_field": "Le etichette vanno in un campo a scelta o di testo.",
  "errors.validation.importer.mapping_locked": "La mappatura si cambia prima dell'esecuzione.",
  "errors.validation.importer.mapping_problem": "{detail}",
  "errors.validation.importer.preview_before_run": "L'anteprima si fa prima dell'esecuzione.",
  "errors.validation.importer.preview_first": "Prima fai l'anteprima.",
  "errors.validation.importer.priority_field": "La priorità va in un campo a scelta esistente, per esempio Priorità.",
  "errors.validation.importer.project_empty":
    "Nessun elemento trovato: controlla la chiave del progetto e i permessi del token.",
  "errors.validation.importer.rollback_status": "Si annullano solo gli import completati o interrotti.",
  "errors.validation.importer.server_http": "{host} ha risposto HTTP {status}: {detail}",
  "errors.validation.importer.space_not_team":
    "Lo spazio {key} non è uno spazio di team: scegli lo spazio di un team o creane uno nuovo.",
  "errors.validation.importer.state_not_startable": "L'import non si può avviare in questo stato ({status}).",
  "errors.validation.importer.token_for_attachments":
    "Per scaricare gli allegati serve di nuovo il token dell'API: non si salva.",
  "errors.validation.importer.token_lost":
    "Il token dell'API non è più in memoria: inseriscilo di nuovo e riprendi l'import.",
  "errors.validation.importer.token_unused": "Questa esecuzione non usa un'API.",
  "errors.validation.importer.work_not_configured":
    "Il work management non è configurato: esegui «regia tenant provision».",
  "errors.validation.knowledge.audience_cannot_read":
    "Il pubblico scelto non contiene persone che possano leggere lo spazio.",
  "errors.validation.knowledge.audience_too_many": "Troppe voci: al massimo {max}.",
  "errors.validation.knowledge.campaign_closed": "La campagna è chiusa.",
  "errors.validation.knowledge.campaigns_limit": "Troppe campagne su questa pagina (massimo {max}).",
  "errors.validation.knowledge.controlled_delete":
    "Un documento controllato approvato non si elimina: rendilo obsoleto.",
  "errors.validation.knowledge.controlled_locked":
    "Il documento è già stato in revisione o approvato: resta controllato, ma si può rendere obsoleto.",
  "errors.validation.knowledge.export_too_many":
    "Troppe pagine da esportare in una volta (massimo {max}): scegli una pagina e le sue sottopagine.",
  "errors.validation.knowledge.move_space_archived": "Lo spazio di destinazione è archiviato.",
  "errors.validation.knowledge.move_space_type": "Lo spazio di destinazione non accetta pagine.",
  "errors.validation.knowledge.move_not_pages":
    "Sotto la pagina c'è qualcosa che non è una pagina: lo spazio non si cambia.",
  "errors.validation.knowledge.move_in_review":
    "Un documento controllato in revisione non si sposta: aspetta l'esito o ritiralo dalla revisione.",
  "errors.validation.knowledge.move_confidential": "Una pagina riservata non cambia spazio.",
  "errors.validation.knowledge.page_in_review":
    "Il documento è in revisione: si modifica dopo l'esito, o ritirandolo dalla revisione.",
  "errors.validation.knowledge.page_obsolete": "Il documento è obsoleto e non si modifica più.",
  "errors.validation.knowledge.page_parent_descendant": "Una pagina non può stare dentro una sua sottopagina.",
  "errors.validation.knowledge.page_parent_self": "Una pagina non può stare dentro sé stessa.",
  "errors.validation.knowledge.page_self_link": "Una pagina non documenta sé stessa.",
  "errors.validation.knowledge.periodic_review_na":
    "La revisione periodica si conferma su un documento controllato approvato con una periodicità.",
  "errors.validation.knowledge.position_reference": "La pagina di riferimento non è tra le sorelle.",
  "errors.validation.knowledge.quote_too_long": "Seleziona una frase di al massimo {max} caratteri.",
  "errors.validation.knowledge.reading_due_past": "La scadenza è già passata.",
  "errors.validation.knowledge.reading_not_controlled": "La conferma di lettura è per i documenti controllati.",
  "errors.validation.knowledge.reading_version_stale": "La versione da leggere è la {version}: ricarica la pagina.",
  "errors.validation.knowledge.reminder_too_soon": "Hai già sollecitato alle {time}: riprova più tardi.",
  "errors.validation.knowledge.reviewers_space": "Revisori e approvatori devono poter leggere lo spazio {space}.",
  "errors.validation.knowledge.role_admin_not_assignable":
    "Il ruolo di amministratore dell'organizzazione non si assegna su uno spazio.",
  "errors.validation.knowledge.role_no_access": "Il ruolo non concede né lettura né scrittura degli elementi.",
  "errors.validation.knowledge.space_access": "Accesso: open o restricted.",
  "errors.validation.knowledge.template_key_format":
    "Chiave del template: minuscole, cifre e _, iniziando con una lettera.",
  "errors.validation.knowledge.threads_limit": "La pagina ha già {max} discussioni: risolvile o eliminane qualcuna.",
  "errors.validation.knowledge.version_current": "È già la versione corrente.",
  "errors.validation.knowledge.zip_no_markdown": "Nello zip non c'è nessun file Markdown (.md).",
  "errors.validation.knowledge.zip_too_big": "Lo zip decompresso supera {mb} MB.",
  "errors.validation.knowledge.zip_too_many_attachments": "Lo zip ha troppi allegati (massimo {max}).",
  "errors.validation.knowledge.zip_too_many_files": "Lo zip contiene troppi file (massimo {max}).",
  "errors.validation.knowledge.zip_too_many_pages": "Lo zip contiene troppe pagine (massimo {max}).",
  "errors.validation.report.period_ends_before_start": "Il periodo finisce prima di cominciare.",
  "errors.validation.report.portal_data_unavailable": "Il dato «{field}» non è disponibile per il tipo «{type}».",
  "errors.validation.report.portal_draft_too_big": "Bozza troppo grande.",
  "errors.validation.guided.file_empty":
    "Da questo file non riesco a leggere il testo. Prova con Word, PDF o testo, oppure incolla quello che serve.",
  "errors.validation.guided.file_long": "Il file è troppo lungo. Incolla solo la parte che serve.",
  "errors.validation.report.portal_drafts_limit": "Hai già 50 bozze: inviane o eliminane qualcuna.",
  "errors.validation.report.portal_field_not_of_type": "Il campo «{field}» non è del tipo «{type}».",
  "errors.validation.report.portal_field_not_planned": "Il campo «{field}» non è previsto nel portale.",
  "errors.validation.report.portal_type_gone": "Tipo di richiesta non più disponibile nel portale.",
  "errors.validation.report.portal_type_no_space": "Nessuno spazio accoglie il tipo «{type}».",
  "errors.validation.report.portal_type_repeated": "Il tipo «{type}» è ripetuto.",
  "errors.validation.report.portal_type_text_limits":
    "Tipo «{type}»: nome fino a 80 caratteri, descrizione fino a 400.",
  "errors.validation.report.portal_type_unavailable": "Tipo di richiesta non disponibile nel portale.",
  "errors.validation.report.regulatory_too_many": "Al massimo 8 indicatori.",
  "errors.validation.report.status_no_previous": "Non c'è un report precedente da confrontare.",
  "errors.validation.report.status_in_project":
    "La richiesta è confluita in un progetto: lo status report si scrive sul progetto.",
  "errors.validation.report.status_not_awaiting": "Il report non è in attesa di presa visione.",
  "errors.validation.report.status_other_requests": "I report sono di richieste diverse.",
  "errors.validation.report.status_period_inverted": "L'inizio del periodo è dopo la fine.",
  "errors.validation.report.status_sent": "Il report è già stato inviato e non si modifica.",
  "errors.validation.views.default_admin_only":
    "Solo un amministratore sceglie la vista predefinita dell'organizzazione.",
  "errors.validation.views.default_must_be_shared":
    "La vista predefinita dell'organizzazione dev'essere condivisa con tutti.",
  "errors.validation.views.group_not_member": "Puoi condividere solo con un gruppo di cui fai parte.",
  "errors.validation.views.group_only_with_group": "Il gruppo si indica solo condividendo con un gruppo.",
  "errors.validation.views.settings_not_object": "Le impostazioni devono essere un oggetto JSON.",
  "errors.validation.views.settings_too_big": "Impostazioni troppo grandi.",
  "errors.validation.views.share_all_admin":
    "Solo un amministratore può condividere una vista con tutta l'organizzazione.",
  "errors.validation.views.view_other_page": "La vista è di un'altra pagina.",
  "errors.validation.views.views_limit": "Hai già 200 viste: eliminane qualcuna.",
  "errors.validation.work.absence_kind": "Tipo di assenza: ferie, malattia, permesso o altro.",
  "errors.validation.work.absence_range": "Il periodo va dal primo all'ultimo giorno, al massimo un anno.",
  "errors.validation.work.approver_mode":
    "Chi approva: il responsabile del team, una persona precisa o un amministratore.",
  "errors.validation.work.bulk_blocked": "{count} elementi bloccati: non è stato cambiato niente.",
  "errors.validation.work.bulk_delete_alone": "«elimina» va da solo: non si combina con altri comandi.",
  "errors.validation.work.bulk_delete_children": "Ha {count} elementi figli: eliminali o spostali prima.",
  "errors.validation.work.bulk_delete_logged":
    "Ha ore registrate: i costi non si perdono, annullalo invece di eliminarlo.",
  "errors.validation.work.bulk_delete_requests": "Le richieste non si eliminano in blocco.",
  "errors.validation.work.bulk_sprint_types": "Solo story, task e bug si pianificano in uno sprint.",
  "errors.validation.work.bulk_too_many": "Al massimo {max} elementi per volta.",
  "errors.validation.work.cells_range": "Da 1 a 400 celle per volta.",
  "errors.validation.work.column_duplicate": "Due colonne con il nome «{name}».",
  "errors.validation.work.column_no_phase": "Colonna «{name}»: indica almeno una fase.",
  "errors.validation.work.column_wip": "Colonna «{name}»: limite WIP tra 0 (nessuno) e 999.",
  "errors.validation.work.columns_too_many": "Al massimo 20 colonne.",
  "errors.validation.work.day_24h": "Al massimo 24 ore in un giorno.",
  "errors.validation.work.day_over_max": "Il {date} supera il massimo di {max} ore al giorno (sono {total}).",
  "errors.validation.work.duration_invalid": "Durata non valida: {detail}",
  "errors.validation.work.element_not_in_space": "{key} non è nello spazio {space}.",
  "errors.validation.work.element_type_only": "Operazione possibile solo su {types}.",
  "errors.validation.work.epic_from_impact": "L'epic si crea da un impatto.",
  "errors.validation.work.hours_in_future": "Non si registrano ore nel futuro.",
  "errors.validation.work.impact_no_team": "L'impatto non ha un team owner.",
  "errors.validation.links.self": "Un elemento non si collega a sé stesso.",
  "errors.validation.links.type_not_allowed": "Questo tipo di collegamento non è ammesso qui.",
  "errors.validation.links.target_type": "Con questo collegamento non si può scegliere quell'elemento.",
  "errors.validation.links.not_removable": "Questo collegamento non si toglie da qui.",
  "errors.validation.work.no_parent": "Questo elemento non sta sotto nessun altro.",
  "errors.validation.work.lane_parent": "Un elemento {type} non può stare sotto {parent_type} {parent}.",
  "errors.validation.work.not_provisioned":
    "Modulo non configurato in questa organizzazione: esegui «regia tenant provision».",
  "errors.validation.work.own_timesheet": "Non puoi decidere il tuo stesso timesheet.",
  "errors.validation.work.parent_type": "Un elemento {type} sta sotto {parents} dello stesso spazio.",
  "errors.validation.work.period_locked": "Il periodo fino al {date} è chiuso: non si registrano più ore.",
  "errors.validation.work.report_group_invalid": "Raggruppamenti non validi: scegli due dimensioni diverse.",
  "errors.validation.work.report_range_too_long": "Al massimo tre anni per volta.",
  "errors.validation.work.space_key_exhausted": "Nessuna chiave libera per {key}.",
  "errors.validation.work.sprint_close_active": "Si chiude solo uno sprint attivo.",
  "errors.validation.work.sprint_end_before_start": "La fine viene prima dell'inizio.",
  "errors.validation.work.sprint_move_target":
    "La destinazione è uno sprint aperto dello stesso spazio, diverso da questo.",
  "errors.validation.work.sprint_no_phase": "Il processo dello sprint non ha una fase {category}.",
  "errors.validation.work.sprint_not_open": "Lo sprint {sprint} è {state}: non riceve elementi.",
  "errors.validation.work.sprint_other_space": "{sprint} non è uno sprint dello spazio {space}.",
  "errors.validation.work.swimlane_invalid": "Swimlane: none, assignee, epic o priority.",
  "errors.validation.work.task_follows_story": "Un task segue l'epic della sua story: sposta la story.",
  "errors.validation.work.time_entry_range": "Le ore di una registrazione sono tra 1 minuto e 24 ore.",
  "errors.validation.work.timesheet_no_approval": "In questa organizzazione il timesheet non va approvato.",
  "errors.validation.work.type_lacks_phase": "Un elemento {type} non ha la fase «{phase}».",
  "errors.validation.work.undo_nothing": "Non c'è un comando da annullare.",
  "errors.validation.work.week_already_submitted": "La settimana è già stata inviata.",
  "errors.validation.work.week_approved": "La settimana del {date} è approvata: non si modifica più.",
  "errors.validation.work.week_empty": "La settimana è vuota: non c'è niente da inviare.",
  "errors.validation.work.week_not_pending": "La settimana non è in attesa di approvazione.",
  "errors.validation.work.week_not_approved": "La settimana non è approvata: le ore si correggono direttamente.",
  "errors.validation.work.no_correction": "Per questa settimana non c'è una richiesta di correzione.",
  "errors.validation.work.sprint_reopen_closed": "Si riapre solo uno sprint chiuso.",
  "errors.validation.work.sprint_cancel_open": "Si annulla solo uno sprint pianificato o attivo.",
  "errors.validation.work.sprint_cancel_active_process":
    "Il processo dello sprint non prevede di annullare uno sprint attivo: chi amministra i processi applica la proposta dalla scheda dello sprint.",
  "errors.validation.work.week_submitted": "La settimana del {date} è stata inviata: richiamala per modificarla.",

  // Messaggi di validazione delle organizzazioni create dall'interfaccia.
  "errors.platform.admin_required": "Solo il superamministratore dell'istanza può gestire le organizzazioni.",
  "errors.validation.organizations.name_invalid": "Scrivi il nome dell'organizzazione (massimo 120 caratteri).",
  "errors.validation.organizations.slug_invalid":
    "Identificativo non valido: minuscole, cifre e trattini, da 2 a 63 caratteri.",
  "errors.validation.organizations.slug_taken":
    "Esiste già un'organizzazione con questo identificativo: scegline un altro.",
  "errors.validation.organizations.language_invalid": "Lingua non supportata.",
  "errors.validation.organizations.currency_invalid": "Valuta non valida: codice di tre lettere, per esempio EUR.",
  "errors.validation.organizations.admin_email_invalid": "L'indirizzo email dell'altro amministratore non è valido.",
  "errors.platform.cannot_suspend_current":
    "Non puoi sospendere l'organizzazione in cui stai lavorando: entra prima in un'altra.",
  "errors.platform.delete_requires_suspended": "Prima sospendi l'organizzazione, poi puoi eliminarla.",
  "errors.platform.delete_confirm_mismatch": "L'identificativo che hai scritto non corrisponde: controllalo e riprova.",
  "errors.platform.tenant_not_found": "Questa organizzazione non esiste più.",
  "errors.tenant.suspended": "L'organizzazione è sospesa: rivolgiti all'amministratore dell'istanza.",

  // Messaggi di validazione del percorso della richiesta.
  "errors.validation.element.correct_phase_not_needed": "Non ci sono fasi già attraversate a cui tornare.",
  "errors.validation.element.correct_phase_target": "Si torna solo in una fase già attraversata.",
  "errors.validation.process.proposal_not_needed":
    "Il processo ha già questo aggiornamento, oppure non serve nella fase in cui si trova.",
  "errors.validation.request_path.of_request": "Il percorso è di una richiesta o di un impatto.",

  "errors.auth.setup_denied": "Codice errato, scaduto o istanza già configurata. Ricarica la pagina per verificare.",
  "errors.auth.setup_fields": "Controlla i dati inseriti. Usa una password di almeno 12 caratteri e fino a 256 byte.",
  "errors.validation.setup.stale": "Qualcuno ha aggiornato la configurazione. Ricarica la guida prima di continuare.",
} satisfies Source;
