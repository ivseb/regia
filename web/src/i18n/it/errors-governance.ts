import type { Source } from "../types";

export default {
  // Errori della cabina di portafoglio: scenari e verbale della seduta.
  "errors.validation.portfolio.scenario_name_required": "Serve un nome per lo scenario.",
  "errors.validation.portfolio.scenario_limit": "Al massimo {max} scenari: eliminane uno.",
  "errors.validation.portfolio.phase_unknown": "La fase «{phase}» non esiste nel processo delle richieste.",
  "errors.validation.portfolio.minutes_no_decisions":
    "Nessun punto ha una decisione: il verbale si genera dopo le decisioni.",
  "errors.validation.portfolio.minutes_no_space": "Non c'è uno spazio di Knowledge in cui puoi scrivere.",

  // Messaggi dei comitati: organo preciso, correzione delle decisioni.
  "errors.validation.governance.merge_same": "Scegli un altro organo in cui riunire questo.",
  "errors.validation.governance.merge_archived": "Uno dei due organi è archiviato: si riuniscono solo organi attivi.",
  "errors.validation.governance.merge_kind": "Si riuniscono solo organi dello stesso tipo.",
  "errors.validation.approval.body_gone":
    "L'organo che deve decidere è archiviato o non c'è più: cambia chi approva in «Chi approva».",
  "errors.validation.who_approves.body_gone":
    "Soglia {rule}, passo {step}: l'organo scelto è archiviato o non c'è più. Scegline un altro.",
  "errors.validation.who_approves.body_ambiguous":
    "Soglia {rule}, passo {step}: ci sono {count} organi «{body}». Scegli quale decide.",
  "errors.validation.approval.reopen_not_decided": "Questo passo non è stato deciso: non c'è niente da correggere.",
  "errors.validation.approval.reopen_later_decided":
    "Dopo questa decisione ne è stata presa un'altra: la richiesta è già andata avanti e non si corregge da qui.",
  "errors.validation.approval.reopen_applied":
    "L'esito di questa approvazione è già stato applicato (budget o trasferimento): non si corregge da qui.",
  "errors.validation.approval.reopen_moved_on":
    "La richiesta è già andata avanti (ora è in «{phase}»): per riportarla indietro usa «Correggi la fase».",
  "errors.validation.approval.reopen_closed":
    "La richiesta di approvazione è stata ritirata o annullata: non c'è niente da correggere.",
  "errors.validation.governance.correct_status": "La seduta è {status}: non ci sono decisioni da correggere.",
  "errors.validation.governance.correct_undecided": "{key} non è ancora stato deciso: registra la decisione.",
  "errors.validation.governance.correct_same": "La decisione è la stessa: cambia l'esito, la nota o le condizioni.",

  // Errori della continuità operativa (docs/development/continuity.md).
  "errors.validation.continuity.not_ready": "La continuità non è ancora preparata in questa organizzazione.",
  "errors.validation.continuity.bia_exists": "Questa capability ha già la BIA {key}.",
  "errors.validation.continuity.bia_locked":
    "La BIA si modifica solo in Bozza: usa «Aggiorna» per riportarla in Bozza.",
  "errors.validation.continuity.bia_incomplete":
    "Per proseguire servono la griglia degli impatti piena, l'RTO e l'RPO.",
  "errors.validation.continuity.not_capability": "La BIA si fa su una capability.",
  "errors.validation.continuity.subject_invalid": "Il test riguarda un'applicazione o una capability.",
  "errors.validation.continuity.test_locked": "Il test è chiuso o annullato: non si modifica più.",
  "errors.validation.continuity.test_type": "Questo tipo di test non è nella configurazione.",
  "errors.validation.continuity.outcome":
    "Esito o rilievi non validi: servono l'esito, la data di esecuzione e, se il test ha rilievi o non è superato, almeno un rilievo.",
  "errors.validation.continuity.config": "La configurazione non è valida: controlla nomi, chiavi, livelli e orizzonti.",
  "errors.validation.continuity.plan_page": "Il piano deve essere una pagina dei documenti.",
  "errors.validation.continuity.plan_target": "Il piano si collega a una capability o a un'applicazione.",
  "errors.validation.continuity.version_conflict":
    "Qualcuno ha salvato la configurazione nel frattempo: ricarica e riprova.",

  // Messaggi di validazione dei controlli vivi: regola di efficacia, proposta e mappatura guidata.
  "errors.validation.grc.proposal_decision_invalid": "Decisione non ammessa: conferma o non confermare.",
  "errors.validation.grc.proposal_not_available": "Il sistema non ha una proposta da decidere per questo controllo.",
  "errors.validation.grc.proposal_note_required": "Spiega perché non confermi la proposta.",
  "errors.validation.grc.rule_condition_invalid": "Condizione non valida: {detail}",
  "errors.validation.grc.rule_empty": "Scrivi almeno una condizione, «efficace se» o «a rischio se».",
  "errors.validation.grc.rule_fact_unknown": "Il dato «{fact}» non esiste per le regole di efficacia.",
  "errors.validation.grc.rule_source_invalid": "La sorgente «{source}» non è ammessa.",

  // Errori delle classi di deroga, dei rinnovi e dei piani di rimedio (internal/modules/deadlines, requirements/exception.go, devsecops/vulnplan.go).
  "errors.validation.waivers.condition_invalid": "La condizione della classe non è valida: {error}",
  "errors.validation.waivers.max_renewals":
    "Questa classe ammette al massimo {max} rinnovi e ne sono già stati usati {used}: serve una richiesta nuova.",
  "errors.validation.waivers.renew_stage": "Si rinnova una deroga o un'eccezione in vigore, o scaduta da poco.",
  "errors.validation.waivers.renew_window":
    "Si rinnova negli ultimi {notice} giorni di validità o fino a {grace} giorni dopo la scadenza.",
  "errors.validation.waivers.renew_pending": "C'è già un rinnovo in corso.",
  "errors.validation.waivers.renew_no_findings":
    "Tutte le vulnerabilità sono già state chiuse: non c'è nulla da rinnovare.",
  "errors.validation.waivers.plan_severity": "Un piano di rimedio si chiede per vulnerabilità alte o critiche.",
  "errors.validation.waivers.plan_critical":
    "Per le vulnerabilità critiche serve una classe di deroga che ammetta il piano di rimedio.",
  "errors.validation.waivers.plan_steps": "Un piano di rimedio ha da 1 a 20 tappe.",
  "errors.validation.waivers.steps_only_plan": "Le tappe si indicano solo per un piano di rimedio.",
  "errors.validation.waivers.step_action": "Tappa {step}: indica cosa si fa.",
  "errors.validation.waivers.step_due": "Tappa {step}: indica entro quando.",
  "errors.validation.waivers.step_due_range":
    "Tappa {step}: la scadenza non può superare la data obiettivo del piano ({until}).",
  "errors.validation.waivers.plan_not_active": "Le tappe si segnano quando il piano è in vigore.",

  // Errori dei fornitori delegati e del loro perimetro (internal/api/suppliers/suppliers.go, migrazione 0231).
  "errors.perimeter.outside": "Questa pagina non è disponibile per le persone dei fornitori.",
  "errors.perimeter.not_supplier": "Il portale è per le persone dei fornitori.",
  "errors.validation.supplier_exists": "Esiste già un fornitore con questo nome.",
  "errors.validation.supplier_archived": "Il fornitore è archiviato: riattivalo prima.",
  "errors.validation.supplier_application": "Scegli un'applicazione del catalogo.",
  "errors.validation.supplier_ends_on": "Serve la data di fine dell'affidamento.",
  "errors.validation.supplier_period": "La fine va dopo l'inizio, al massimo un anno dopo.",
  "errors.validation.supplier_assigned":
    "L'applicazione è già affidata a questo fornitore: revoca l'affidamento in corso per cambiarne le date.",
  "errors.validation.supplier_action": "Azione non disponibile per i fornitori.",
  "errors.validation.supplier_work.no_space": "L'applicazione non ha ancora uno spazio di lavoro dove creare difetti.",
  "errors.validation.supplier_no_roles":
    "Una persona del fornitore non riceve ruoli né gruppi: vede solo le applicazioni affidate al suo fornitore.",

  // Errori degli indicatori e del monitoraggio.
  "errors.validation.indicators.measure_required": "Scegli la misura.",
  "errors.validation.indicators.measure_unknown": "La misura «{measure}» non c'è nel catalogo di questa installazione.",
  "errors.validation.indicators.param_invalid": "Il valore del parametro «{param}» non è tra quelli ammessi.",
  "errors.validation.indicators.query_invalid": "La ricerca non è valida: {detail}",
  "errors.validation.indicators.key_taken": "Esiste già un indicatore con la chiave «{key}».",
  "errors.validation.indicators.key_fixed": "La chiave di un indicatore non si cambia.",
  "errors.validation.indicators.key_invalid":
    "La chiave usa minuscole, cifre e trattini bassi e comincia con una lettera.",
  "errors.validation.indicators.area_invalid": "Scegli un'area di lavoro dall'elenco.",
  "errors.validation.indicators.aggregate_invalid": "Scegli come si calcola: conteggio, rapporto, media o massimo.",
  "errors.validation.indicators.unit_invalid": "Scegli l'unità: percentuale, numero o giorni.",
  "errors.validation.indicators.period_invalid": "Scegli il periodo dell'indicatore.",
  "errors.validation.indicators.direction_invalid": "Dì se un valore più alto è meglio o peggio.",
  "errors.validation.indicators.denominator_required":
    "Un rapporto ha bisogno di un denominatore: scegli la misura su cui dividere.",
  "errors.validation.indicators.breakdown_unsupported": "Questa misura non si può scomporre per un campo.",
  "errors.validation.indicators.threshold_range": "La soglia va da 0 a 1000.",

  // Errori di validazione dei processi (Configurazione → Processi). Il code arriva dal server
  // (engine.InvalidCode); in italiano si mostra il dettaglio del server, qui c'è il testo per l'inglese.
  "errors.validation.process.priority_required":
    "La priorità è obbligatoria quando il processo non ha una condizione: vale per tutti gli elementi del tipo.",
  "errors.validation.process.priority_negative": "La priorità è un numero intero, zero o positivo.",
  "errors.validation.process.resume_not_needed":
    "La richiesta non è in una fase senza uscita: non c'è niente da abilitare.",
  "errors.validation.process.resume_draft_open":
    "Il processo ha una bozza aperta: pubblicala o scartala dalla pagina del processo, poi riprova.",

  // Messaggi di validazione dell'ambiente di prova.
  "errors.validation.sandbox.not_linked": "Non c'è nessun ambiente di prova collegato a questa organizzazione.",
  "errors.validation.sandbox.exists": "Esiste già un ambiente di prova collegato: entra in quello o ricrealo.",
  "errors.validation.sandbox.in_sandbox":
    "Questo è già un ambiente di prova: la prova si crea dall'organizzazione principale.",
  "errors.validation.sandbox.slug_taken":
    "Esiste già un'organizzazione con l'identificativo della prova: contatta chi amministra la piattaforma.",
  "errors.conflict.sandbox_scorecard":
    "Non puoi ricreare l’ambiente di prova perché perderesti le schede di valutazione pubblicate.",
  "errors.validation.sandbox.nothing_selected": "Scegli almeno un oggetto da promuovere.",
  "errors.validation.sandbox.item_unknown":
    "Uno degli oggetti scelti non è più tra le differenze: ricarica la pagina e scegli di nuovo.",
  "errors.validation.sandbox.dependency":
    "Un oggetto richiede qualcosa che nel principale non c'è: promuovi insieme anche quello (di solito il campo o il tipo che usa).",

  // Messaggio di validazione del confronto tra due dati nelle condizioni dei processi.
  "errors.validation.rule.ref_unknown":
    "Un dato scelto come termine di confronto non esiste per questo tipo di elemento: scegli un altro dato dall'elenco.",

  // Messaggi di validazione delle regole «Quando… allora…» dei processi.
  "errors.validation.rule.key_invalid": "La chiave della regola non è valida: usa minuscole, cifre e trattino basso.",
  "errors.validation.rule.key_duplicate": "Due regole hanno la stessa chiave.",
  "errors.validation.rule.event_invalid": "L'evento della regola non è valido: scegli un evento dal menu «Quando».",
  "errors.validation.rule.phase_unknown": "La fase dell'evento non esiste nel processo.",
  "errors.validation.rule.condition_invalid": "La condizione della regola non è valida.",
  "errors.validation.rule.no_actions": "La regola non fa nulla: aggiungi almeno un'azione.",
  "errors.validation.rule.kind_required": "Scegli il tipo di azione.",
  "errors.validation.rule.kind_invalid": "Il tipo di azione non è valido.",
  "errors.validation.rule.action_unknown": "Questa azione non è disponibile.",
  "errors.validation.rule.role_required": "Scegli il ruolo da assegnare.",
  "errors.validation.rule.target_required": "Scegli un gruppo oppure un membro a cui assegnare il ruolo.",
  "errors.validation.rule.role_unknown": "Il ruolo scelto non esiste.",
  "errors.validation.rule.group_unknown": "Il gruppo scelto non esiste.",
  "errors.validation.rule.member_unknown": "Il membro scelto non esiste o non è attivo.",
  "errors.validation.rule.param_required": "Nell'azione manca un dato obbligatorio.",
  "errors.validation.rule.param_invalid": "Un dato dell'azione non è valido.",
  "errors.validation.rule.review_scope":
    "Questo tipo di valutazione non si apre dagli elementi di questo processo: i tipi per richiesta e impatto si aprono dal processo delle richieste, quelli per progetto e work package dai processi del progetto.",
  "errors.validation.rule.field_unknown": "Il campo dell'evento «cambia il campo» non è del tipo di elemento.",
  "errors.validation.rule.date_unknown": "La data dell'evento a tempo non è del tipo di elemento.",
  "errors.validation.rule.phase_target_unknown": "La fase di arrivo dell'azione «Cambia fase» non esiste nel processo.",
} satisfies Source;
