import type { Source } from "../types";

export default {
  // Errore dell'aggiornamento di un elemento chiuso (accordatura A).
  "errors.validation.element.closed": "{key} è chiuso: per modificarlo riaprilo.",

  // Errori del modo di consegna dei work package (accordatura B): internal/modules/projects/items.go.
  "errors.validation.projects.mode_locked_epic":
    "Il work package ha già un'epic sulla board: il modo di consegna non si cambia.",
  "errors.validation.projects.mode_locked_activities":
    "Il work package ha già delle attività: il modo di consegna non si cambia.",

  "errors.validation.element.in_approval":
    "{key} è in approvazione: per modificarla ritira la richiesta di approvazione.",

  // Errori di «un solo budget» (accordatura 2 B): internal/modules/finance/alloc.go.
  "errors.validation.finance.allocation_wrong_node":
    "Lo stanziamento deve essere il nodo dell'elemento del budget o di un'unità, in un periodo dello stesso esercizio.",

  // Errori dei rilasci pianificati e degli elementi collegati a mano (verifica per compiti, tema
  // «Rilasci»; internal/modules/devsecops/plans.go e certification.go).
  "errors.validation.devsecops.service_unknown": "Servizio sconosciuto: {service}.",
  "errors.validation.devsecops.change_other_request": "Il change {change} è già collegato a un'altra richiesta.",
  "errors.validation.devsecops.plan_duplicate": "C'è già un rilascio pianificato {version} in {environment}.",
  "errors.validation.devsecops.asset_release_duplicate":
    "{asset} ha già un rilascio con il change {change}: modifica quello.",
  "errors.validation.devsecops.asset_release_empty": "Scegli almeno un'applicazione che esce.",
  "errors.validation.devsecops.asset_version_required": "Indica la versione di {name}, oppure toglila dal rilascio.",
  "errors.validation.devsecops.not_in_asset": "Non fa parte dell'asset: {name}.",
  "errors.validation.devsecops.plan_not_open":
    "Il rilascio non è più pianificato: è già arrivato dalla pipeline o è stato annullato.",
  "errors.validation.devsecops.window_order": "La finestra deve finire dopo il suo inizio.",
  "errors.validation.devsecops.item_already_linked": "{key} è già stato aggiunto a mano a questo rilascio.",
  "errors.validation.devsecops.cert_no_releases":
    "Il change {change} non ha ancora nessun rilascio, né dalla pipeline né pianificato: non c'è niente da certificare.",
  "errors.validation.devsecops.asset_release_out": "Una parte del rilascio è già uscita: il change non si cambia più.",

  // Errori della verifica per compiti, tema «Portale e progetti» (ondata-compiti-c.ts): «Chiedi un aggiornamento» al PM.
  "errors.validation.report.ask_update_no_manager":
    "Non c'è un PM a cui chiedere l'aggiornamento: indicalo tra le persone coinvolte.",
  "errors.validation.report.ask_update_self":
    "L'aggiornamento lo chiederesti a te stesso: aggiorna direttamente lo stato di avanzamento.",
  "errors.validation.report.ask_update_recent": "Hai già chiesto un aggiornamento nell'ultima ora.",

  // Errori del ritiro e del sollecito delle approvazioni, dei dati della domanda e di «Chi approva»
  // (verifica di usabilità, prima ondata: B1, G4, G5, G7, G8).
  "errors.validation.approval.role_missing":
    "{type} {key}: manca «{role}». Assegnalo in Persone e ruoli prima di chiedere l'approvazione.",
  "errors.validation.approval.withdraw_subject":
    "Questa approvazione non si ritira da qui: usa il comando della sua pagina.",
  "errors.validation.approval.reminded_recently":
    "La decisione è già stata sollecitata nelle ultime ore: riprova domani.",
  "errors.validation.demand.reason_mandatory":
    "Scrivi perché cambia l'obbligo normativo: sposta la richiesta in graduatoria e resta nella storia.",
  "errors.validation.demand.reason_after_approval": "La richiesta è già approvata: scrivi perché cambia la stima.",
  "errors.validation.chi_approva.due_days": "La scadenza va da 0 (nessuna) a {max} giorni lavorativi.",

  // Errori delle rifiniture dopo la quarta ondata: motivazione dei cambi di ruolo (stakeholders.go) e dei
  // passaggi con avvisi dei moduli (engine/avvisi_passaggio.go).
  "errors.validation.stakeholder_reason": "Scrivi perché cambi o togli il ruolo: la motivazione resta nella storia.",
  "errors.validation.transition_warning_reason":
    "Per procedere nonostante gli avvisi scrivi perché: la motivazione resta nella storia.",

  // Errori delle firme «tutti o uno», del gruppo come approvatore e del ruolo mancante sul documento (K1 e K9, 10/12/2026).
  "errors.validation.approval.already_signed": "Hai già firmato questo passo: mancano le firme delle altre persone.",
  "errors.validation.approval.group_gone":
    "Il gruppo che deve approvare non c'è più: cambia chi approva in «Chi approva».",
  "errors.validation.approval.group_empty":
    "Il gruppo «{group}» non ha membri attivi: aggiungili in «Persone e gruppi» o cambia chi approva in «Chi approva».",
  "errors.validation.approval.role_missing_control":
    "{type} {key}: manca «{role}». Sceglilo in «Altro → Documento controllato» prima di chiedere l'approvazione.",
  "errors.validation.approval.role_unassignable":
    "{type} {key}: il passo chiede «{role}», che su un documento non si assegna. Chi gestisce le approvazioni può cambiare il passo in «Chi approva», per esempio scegliendo un gruppo.",
  "errors.validation.chi_approva.group_unknown": "Soglia {rule}, passo {step}: il gruppo scelto non esiste.",
  "errors.validation.chi_approva.step_mode":
    "Soglia {rule}, passo {step}: scegli se devono firmare tutti o ne basta uno.",

  // Errori della «Chiedi il budget alla finanza» (internal/api/dafare_budget.go).
  "errors.validation.budget.ask_approved": "Il budget è già approvato: non serve chiederlo alla finanza.",

  // Messaggi della quarta ondata di usabilità (4B): rischi segnalati, passaggio di consegne,
  // eliminazione degli elementi e archiviazione dei team.
  "errors.validation.risk.report_fields":
    "Chi segnala un rischio indica titolo, descrizione, categoria, valutazione inerente e cosa è esposto: titolare, residuo e trattamento li decide il risk manager.",
  "errors.validation.risk.report_controls": "I controlli che mitigano il rischio li collega il risk manager.",
  "errors.validation.handover.to": "Scegli un'altra persona attiva a cui passare le consegne.",
  "errors.validation.element.delete_type": "{type} non si elimina da qui: chiudilo con il suo processo.",
  "errors.validation.element.delete_history": "{key} ha una storia: non si elimina, chiudilo con il suo processo.",
  "errors.validation.team.archive_apps": {
    one: "Il team possiede {count} applicazione: passala prima a un altro team.",
    other: "Il team possiede {count} applicazioni: passale prima a un altro team.",
  },
} satisfies Source;
