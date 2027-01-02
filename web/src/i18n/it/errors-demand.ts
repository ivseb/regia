import type { Source } from "../types";

export default {
  // Messaggi di validazione della procedura «Coinvolgi un team».
  "errors.validation.involve.nothing": "Scegli cosa fa il team: un parere, del lavoro o tutti e due.",
  "errors.validation.involve.process_type": "Scegli il processo di un tipo di richiesta.",
  "errors.validation.involve.draft_open":
    "Il processo ha una bozza non pubblicata: pubblicala o scartala, poi riprova.",
  "errors.validation.involve.no_version": "Il processo non ha ancora una versione pubblicata.",
  "errors.validation.involve.new_team_forbidden":
    "Per creare un team nuovo serve il permesso di modificare l'architettura: scegli un team che c'è già.",
  "errors.validation.involve.phase_unknown": "La fase «{phase}» non esiste nel processo.",

  // Errori delle letture per modulo (internal/engine/visibility/type_reads.go, internal/api/shared/portal.go).
  "errors.element.read_denied.risk":
    "Questo rischio lo vedi solo in breve: per aprirlo serve il permesso «Vedere i rischi». Chiedilo a chi amministra l'organizzazione.",
  "errors.element.read_denied.incident":
    "Questo incidente lo vedi solo in breve: per aprirlo serve il permesso «Vedere gli incidenti». Chiedilo a chi amministra l'organizzazione.",
  "errors.element.read_denied.ict_provider":
    "Di questo fornitore vedi solo il nome: per aprire la scheda e i contratti serve il permesso «Vedere fornitori e contratti». Chiedilo a chi amministra l'organizzazione.",
  "errors.element.read_denied":
    "Questo elemento lo vedi solo in breve: per aprirlo serve il permesso {perm}. Chiedilo a chi amministra l'organizzazione.",
  "errors.auth.portal_only": "Questa pagina non fa parte del portale.",

  // Errori dei chiarimenti.
  "errors.validation.report.clarify_closed": "La richiesta è chiusa: non c'è più niente da chiarire.",
  "errors.validation.report.clarify_answered": "Hai già risposto a questa domanda.",
  "errors.validation.report.return_none":
    "La richiesta non è stata rimandata indietro: non c'è una domanda a cui rispondere.",

  // Messaggi di validazione del portale: richiesta modificata in bozza e sponsor.
  "errors.validation.portal.sponsor_member": "Scegli una persona attiva come sponsor.",
  "errors.validation.portal.sponsor_mode": "La scelta dello sponsor non è valida.",
  "errors.validation.portal.edit_not_draft": "La richiesta si modifica dal portale solo finché non è presa in carico.",

  // Messaggi di validazione del catalogo del portale (voci, moduli e instradamento).
  "errors.validation.portal.entry_text_limits":
    "Nella voce il nome va da 1 a 80 caratteri, la descrizione fino a 400 e la categoria fino a 60.",
  "errors.validation.portal.entry_key_taken": "Esiste già una voce con la chiave «{key}».",
  "errors.validation.portal.group_unknown": "Il gruppo scelto non esiste.",
  "errors.validation.portal.nothing_to_publish": "Non ci sono modifiche da pubblicare.",
  "errors.validation.portal.form_text_limits": "Un testo del modulo è troppo lungo (massimo {max} caratteri).",
  "errors.validation.portal.form_too_many_steps": "Il modulo può avere al massimo {max} passi.",
  "errors.validation.portal.form_field_unknown": "Il campo «{field}» non si può usare in questa voce.",
  "errors.validation.portal.form_field_repeated": "Il campo «{field}» compare due volte nel modulo.",
  "errors.validation.portal.condition_invalid": "La condizione di «{field}» non è valida.",
  "errors.validation.portal.route_too_many": "Le regole di instradamento sono al massimo {max}.",
  "errors.validation.portal.route_priority_invalid": "Nella regola {rule} la priorità non è valida.",
  "errors.validation.portal.route_target_required": "Nella regola {rule} indica il ruolo e un team oppure un gruppo.",
  "errors.validation.portal.route_role_unknown": "Nella regola {rule} il ruolo scelto non esiste.",
  "errors.validation.portal.route_target_unknown": "Nella regola {rule} il team o il gruppo scelto non esiste.",
  "errors.validation.portal.field_required": "Il campo «{field}» è obbligatorio.",
  "errors.validation.portal.support_text": "Scrivi una riga per dire che hai la stessa esigenza.",
  "errors.validation.discovery.reach_start": "Scegli da una a cinque applicazioni da cui parte il lavoro.",
  "errors.validation.discovery.document_picture": "Prima aggiorna il quadro: il documento nasce da lì.",
  "errors.validation.discovery.document_parts": "Il documento ha già troppe parti: togline una.",
  "errors.validation.discovery.document_text": "Scrivi il testo della parte, in 6.000 caratteri al massimo.",
  "errors.validation.discovery.document_app": "Indica l’applicazione e che cosa le succede.",
  "errors.validation.discovery.document_apps": "Il documento ha già troppe applicazioni: togline una.",
  "errors.validation.discovery.document_long": "Il testo è troppo lungo per una richiesta: accorcia qualche parte.",
  "errors.validation.discovery.attach_private":
    "Questa richiesta è riservata, o sta in uno spazio ad accesso ristretto: il suo testo non può entrare in una Discovery.",
  "errors.validation.discovery.attach_closed":
    "Questa richiesta è già stata valutata o chiusa: il suo testo non si cambia più.",
  "errors.validation.discovery.reach_code": "Di queste applicazioni Regia non può leggere il codice.",
  "errors.validation.discovery.creators":
    "Una delle persone, dei gruppi o dei reparti scelti non c’è più, o non può usare Discovery. Toglila e salva di nuovo.",
  "errors.validation.discovery.file_unreadable":
    "Dal file non si ricava testo. Prova con un documento non scansionato oppure incolla il testo.",
  "errors.validation.discovery.file_too_long": "Il testo del file supera {max} caratteri. Dividilo in più file.",
  "errors.validation.portal.too_many_files": "Al massimo {max} allegati per richiesta.",

  // Messaggi di validazione della riassegnazione di un passo di approvazione (internal/engine/approval/reassign.go).
  "errors.validation.approval.reassign_reason": "Scrivi perché riassegni il passo: resta nella storia della richiesta.",
  "errors.validation.approval.reassign_closed":
    "Il passo è già deciso o la richiesta è chiusa: non si può riassegnare.",
  "errors.validation.approval.reassign_member":
    "Scegli una persona attiva dell'organizzazione (non un utente del solo portale).",
  "errors.validation.approval.reassign_requester":
    "Chi ha chiesto l'approvazione non può deciderla: scegli un'altra persona.",
  "errors.validation.approval.reassign_same": "Il passo è già di questa persona.",
  "errors.validation.approval.reassign_excluded":
    "Questa persona ha chiesto l'approvazione o ne ha già deciso un altro passo: scegli un'altra persona.",

  // La richiesta ferma dopo l'ingresso in portafoglio (internal/modules/demand/frozen.go).
  "errors.validation.demand.frozen":
    "La richiesta è in portafoglio: si cambia solo il budget. Per cambiare il perimetro serve una change request del progetto.",

  // Errori di «Non mi serve più» e «Proponi al comitato».
  "errors.validation.report.close_already_closed": "La richiesta è già chiusa.",
  "errors.validation.report.close_withdraw_direct":
    "Da questa fase puoi ritirare la richiesta da solo: non serve chiedere.",
  "errors.validation.report.close_already_asked": "Hai già chiesto di chiuderla: attendi la risposta.",
  "errors.validation.report.close_answered": "La richiesta di chiusura è già stata decisa.",
  "errors.validation.report.close_not_possible":
    "Da questa fase la richiesta non si chiude con un passaggio: rispondi al richiedente.",
  "errors.validation.report.nudge_no_follower":
    "La richiesta non ha ancora chi la segue: ti avviseremo quando viene presa in carico.",
  "errors.validation.report.nudge_recent": "Hai già sollecitato nelle ultime 24 ore: riprova domani.",
  "errors.validation.governance.proposal_no_officer":
    "«{body}» non ha né segretario né presidente: indicalo nella configurazione dell'organo.",
  "errors.validation.governance.proposal_no_meeting":
    "«{body}» non ha sedute in programma: fissane una dal calendario degli organi.",
  "errors.validation.governance.proposal_open": "{body}: la richiesta è già stata proposta e attende il segretario.",
  "errors.validation.governance.proposal_closed": "La proposta è già stata trattata.",

  // Messaggi di validazione del ritorno alla richiesta e della condizione libera senza tipo unico in «Chi approva».
  "errors.validation.sendback.phase_unknown": "La fase «{phase}» non esiste nel processo della richiesta.",
  "errors.validation.sendback.project_closed": "Il progetto è già chiuso o annullato.",
  "errors.validation.sendback.not_configured":
    "Il ritorno alla richiesta non è configurato: nelle impostazioni del portale scegli la fase in cui la richiesta torna al business.",
  "errors.validation.sendback.no_request": "Il progetto non ha una richiesta aperta a cui tornare.",
  "errors.validation.sendback.request_closed": "La richiesta è già chiusa.",
  "errors.validation.sendback.already_open": "La richiesta è già tornata al business e aspetta la sua decisione.",
  "errors.validation.sendback.transition_missing":
    "Il processo non prevede il passaggio da «{from}» a «{to}»: aggiungilo come passaggio di sistema o scegli un'altra fase.",
  "errors.validation.sendback.nothing_to_decide": "La richiesta non aspetta nessuna decisione.",
  "errors.validation.sendback.approval_phase_missing": "Il processo della richiesta non ha la fase «Approvazione».",
  "errors.validation.sendback.project_cannot_cancel": "Il processo del progetto non ha una fase di annullamento.",
  "errors.validation.sendback.decision_pending":
    "La richiesta aspetta la decisione del business: la chiusura la decide lui dal portale.",
  "errors.validation.who_approves.if_fact_not_common":
    "Regola {rule}: il dato «{fact}» non c'è in tutti gli elementi su cui si decide. Scegli tra i dati comuni.",

  // Errori e registro del triage delle vulnerabilità (dichiarazioni VEX, internal/modules/devsecops/vulns/vulnvex.go).
  "errors.validation.devsecops.vex_cve":
    "Identificativo non valido: scrivi la CVE (es. CVE-2024-3094) o l'avviso (GHSA-…).",
  "errors.validation.devsecops.vex_until_past": "La scadenza della dichiarazione deve essere nel futuro.",
  "errors.validation.devsecops.vex_too_long": "Una dichiarazione dura al massimo un anno, poi si rivede.",
  "errors.validation.devsecops.vex_application": "Scegli un'applicazione del catalogo.",
  "errors.validation.devsecops.vex_duplicate":
    "C'è già una dichiarazione in vigore per questa CVE con lo stesso pacchetto e la stessa applicazione: ritirala prima.",
  "errors.validation.devsecops.vex_revoked": "La dichiarazione è già stata ritirata.",
  "errors.validation.devsecops.vex_security_only":
    "Una dichiarazione per tutte le applicazioni la scrive solo chi fa sicurezza: scegli un'applicazione del tuo team.",
  "errors.validation.devsecops.vex_not_lead":
    "Puoi dichiarare solo per le applicazioni del team che guidi; per le altre chiedi a chi fa sicurezza.",
  "errors.validation.devsecops.join_self": "Non puoi riunire un'applicazione con sé stessa.",
  "errors.validation.devsecops.join_third_party": "Si riuniscono solo applicazioni di terze parti.",
  "errors.validation.devsecops.join_confidential": "Le applicazioni da riunire devono avere la stessa riservatezza.",

  // Errori delle azioni d'ufficio dell'amministratore (internal/engine/config/by_admin.go).
  "errors.validation.by_admin_reason":
    "Stai agendo d'ufficio, da amministratore: scrivi perché. Resta nella storia e lo legge chi doveva agire.",

  // Messaggi di validazione dei campi di uscita e della forzatura dell'esito.
  "errors.validation.reviews.outcome_override_reason":
    "Il questionario proponeva un altro esito: scrivi nella motivazione perché lo cambi.",
  "errors.validation.reviews.output_too_many": "Troppi campi da scrivere: al massimo 20.",
  "errors.validation.reviews.output_field_unknown":
    "Il campo «{field}» non è di un elemento a cui si applica questa valutazione.",
  "errors.validation.reviews.output_field_repeated": "Il campo «{field}» è scritto da due voci: tienine una.",
  "errors.validation.reviews.output_source_invalid":
    "Da dove prendere il valore non è valido: scegli l'esito, il punteggio, la percentuale o una risposta.",
  "errors.validation.reviews.output_numeric":
    "Il punteggio si scrive in un campo numerico o in un campo a scelta con le fasce: «{field}» non lo è.",
  "errors.validation.reviews.output_no_options": "Il campo «{field}» non ha opzioni: togli la traduzione.",
  "errors.validation.reviews.output_map_required": "Il campo «{field}» è a scelta: indica quale opzione scrivere.",
  "errors.validation.reviews.output_option_unknown": "«{option}» non è un'opzione del campo «{field}».",
  "errors.validation.reviews.output_outcome_unknown":
    "L'esito «{outcome}» non è tra quelli di questo tipo di valutazione.",
  "errors.validation.reviews.output_band_invalid": "La fascia «{band}» deve essere un numero: il minimo della fascia.",
  "errors.validation.rule.review_unknown":
    "Il tipo di valutazione dell'evento «si conclude la valutazione» non esiste.",

  // Errori del disaccordo sull'esito di una valutazione.
  "errors.validation.reviews.dispute_not_concluded":
    "Il disaccordo si apre sull'esito di una valutazione conclusa e in vigore.",
  "errors.validation.reviews.dispute_open": "Il disaccordo è già aperto: aspetta la decisione del livello sopra.",
  "errors.validation.reviews.dispute_decided":
    "Sul disaccordo ha già deciso il livello sopra. Per rifare la valutazione se ne apre una nuova.",
  "errors.validation.reviews.dispute_subject_closed":
    "La richiesta o il progetto è chiuso: l'esito non si discute più.",
  "errors.validation.reviews.dispute_none": "Non c'è un disaccordo da decidere su questa valutazione.",

  // Errori del dossier e dei requisiti sul progetto (docs/development/project-requirements-dossier.md).
  "errors.validation.requirements.wp_not_of_project": "Il work package non è di questo progetto.",
  "errors.validation.reviews.output_answer_type": "Il campo «{field}» non è compatibile con la domanda «{question}».",
  "errors.validation.reviews.output_answer_value": "«{answer}» non è una risposta possibile alla domanda «{question}».",
  "errors.validation.reviews.output_outcome_text":
    "L'esito si scrive in un campo di testo o a scelta: «{field}» non lo è.",
  "errors.validation.reviews.output_answer_unknown": "La domanda «{question}» non esiste nel modello pubblicato.",
  "errors.validation.reviews.revisit_none": "La valutazione non è segnata da rivedere.",
  "errors.validation.demand.drivers_many": "Le motivazioni sono troppe: tienine al massimo 30.",
  "errors.validation.demand.drivers_twice": "Due motivazioni hanno lo stesso nome: cambiane una.",
  "errors.validation.demand.questions_many": "Ci sono già troppe domande: rispondi o togline qualcuna.",
  "errors.validation.demand.verify_empty": "Non c’è ancora una stima da verificare.",
} satisfies Source;
