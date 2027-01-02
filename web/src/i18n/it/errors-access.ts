import type { Source } from "../types";

export default {
  // Errori della revisione degli accessi e delle scadenze (internal/modules/access, admin/expiry.go).
  "errors.admin.no_lasting_admin":
    "Operazione non consentita: deve restare almeno un amministratore attivo senza scadenza.",
  "errors.access.expiry_self": "Non puoi mettere una scadenza al tuo accesso: lo fa un altro amministratore.",
  "errors.access.closed": "La campagna è chiusa: non cambia più.",
  "errors.access.not_draft": "Questo si fa solo in bozza: la campagna è già stata lanciata.",
  "errors.access.not_open": "Si fa solo nelle campagne aperte.",
  "errors.access.self_review": "Nessuno rivede i propri accessi: la voce va a un altro revisore.",
  "errors.access.already_applied": "La revoca ha già avuto effetto: la decisione non si cambia.",
  "errors.access.gone": "L'accesso non c'è più.",
  "errors.validation.assignment.role": "Ruolo inesistente.",
  "errors.validation.assignment.unit_scope": "Questo ruolo non si assegna su un'unità.",
  "errors.validation.assignment.holder": "Indica una persona attiva, un gruppo o un'unità.",
  "errors.validation.assignment.dates": "Date non valide: la fine non può venire prima dell'inizio.",
  "errors.validation.assignment.reason": "Scrivi il motivo dell'incarico.",
  "errors.validation.sponsor_opener":
    "Chi ha aperto la richiesta non può esserne lo sponsor, perché approverebbe da solo il budget che chiede. Scegli un'altra persona. Chi amministra può permetterlo in Configurazione → Persone → Ruoli.",
  "errors.validation.sponsor_self":
    "Nella richiesta di un'altra persona non puoi nominare te stesso sponsor: lo fa chi l'ha aperta, un collega o chi amministra.",
  "errors.validation.assignment.self_through":
    "Fai parte del gruppo o del reparto scelto, e riceveresti un permesso che oggi non hai. Scegli le persone una per una, o chiedilo a chi amministra.",
  "errors.validation.assignment.self":
    "Non puoi assegnare un incarico a te stesso: lo fa chi è sopra di te o chi amministra.",
  "errors.validation.share.level": "Scegli se l'unità vede o collabora.",
  "errors.validation.share.reason": "Scrivi il motivo.",
  "errors.validation.share.unit": "Scegli un'unità attiva dell'organizzazione, diversa da quella responsabile.",
  "errors.validation.access.account_invalid":
    "Il conto alla riga {row} non ha un identificativo o ha campi troppo lunghi.",
  "errors.validation.access.application": "Applicazione inesistente nel catalogo.",
  "errors.validation.access.bad_date": "Data non valida: usa AAAA-MM-GG.",
  "errors.validation.access.controls": "Al massimo 50 controlli.",
  "errors.validation.access.csv_encoding": "Il file deve essere in UTF-8.",
  "errors.validation.access.csv_header":
    "Il CSV deve avere l'intestazione, con la colonna del conto (utente) o l'email.",
  "errors.validation.access.decision": "Scegli se confermare o revocare.",
  "errors.validation.access.due_past": "La scadenza deve essere oggi o nel futuro.",
  "errors.validation.access.empty": "Nel perimetro non c'è nessun accesso da rivedere.",
  "errors.validation.access.evidence_days": "La validità dell'evidenza va da 1 a 1095 giorni.",
  "errors.validation.access.expiry_past": "La scadenza deve essere nel futuro.",
  "errors.validation.access.expiry_too_far": "La scadenza può essere al massimo fra cinque anni.",
  "errors.validation.access.import_empty":
    "Un import completo vuoto toglierebbe tutti i conti: usa la modalità «solo aggiunte e modifiche» o controlla il file.",
  "errors.validation.access.import_mode": "Modalità dell'import non valida.",
  "errors.validation.access.items": "Scegli fra 1 e 5000 voci.",
  "errors.validation.access.kind": "Scegli che cosa rivedere: Regia o le applicazioni.",
  "errors.validation.access.launched": "Perimetro e revisori si scelgono prima del lancio: ora si riassegnano le voci.",
  "errors.validation.access.no_accounts": "L'applicazione {application} non ha conti importati: importali prima.",
  "errors.validation.access.no_applications": "Scegli almeno un'applicazione.",
  "errors.validation.access.no_parts": "Scegli che cosa rivedere.",
  "errors.validation.access.note_required": "Scrivi il motivo.",
  "errors.validation.access.part": "Voce della campagna non valida.",
  "errors.validation.access.reminder_days": "Promemoria ogni 1-60 giorni.",
  "errors.validation.access.reviewer": "Revisore inesistente o non attivo.",
  "errors.validation.access.reviewer_key": "Il revisore si sceglie per gruppo, ruolo, applicazione o per gli esterni.",
  "errors.validation.access.scope_id": "Ruolo o gruppo inesistente.",
  "errors.validation.access.title": "Serve un titolo, al massimo 200 caratteri.",
  "errors.validation.access.too_many": "Troppe voci per una campagna: restringi il perimetro.",
  "errors.validation.access.too_many_accounts": "Al massimo 50.000 conti per import.",
  "errors.validation.access.undecided": "Alla chiusura le voci non decise si mantengono o si revocano.",

  // Messaggi di validazione dello spazio dell'auditor.
  "errors.validation.audit.conclusion_invalid": "Conclusione non ammessa: esaminato o da chiarire.",
  "errors.validation.audit.control_not_in_scope": "Il controllo non è nel perimetro dell'incarico.",
  "errors.validation.audit.engagement_closed": "L'incarico è chiuso: non si può aggiungere altro.",
  "errors.validation.audit.evidence_not_found": "Evidenza inesistente: controlla la chiave.",
  "errors.validation.audit.finding_closed": "Il rilievo è già chiuso.",
  "errors.validation.audit.framework_unknown": "La norma indicata non esiste.",
  "errors.validation.audit.no_assignee": "Il controllo non ha un responsabile: indica a chi chiedere l'evidenza.",
  "errors.validation.audit.note_required":
    "Scrivi una nota: serve per un esito non conforme o da chiarire e per chiudere un rilievo.",
  "errors.validation.audit.outcome_invalid": "Esito non ammesso: conforme, non conforme o da chiarire.",
  "errors.validation.audit.period_invalid": "La fine del periodo precede l'inizio.",
  "errors.validation.audit.plan_required": "Scrivi il piano d'azione.",
  "errors.validation.audit.request_not_open": "La richiesta non è più aperta.",
  "errors.validation.audit.response_required": "Scrivi la risposta o indica un link o un'evidenza.",
  "errors.validation.audit.sample_empty": "Il controllo non ha evidenze nel periodo da campionare.",
  "errors.validation.audit.sample_size_invalid": "La dimensione del campione va da 1 a 200.",
  "errors.validation.audit.severity_invalid": "Gravità non ammessa: bassa, media, alta o critica.",

  // Errori di «Chi approva» per la condizione libera di una regola.
  "errors.validation.who_approves.if_invalid": "La regola {rule} ha una condizione che non si capisce: {error}",
  "errors.validation.who_approves.if_order":
    "La regola {rule} non scatta mai: una regola prima, senza condizione, vale già per tutti i casi. Mettila per ultima.",
  "errors.validation.who_approves.if_uncovered":
    "L'ultima regola deve valere per tutto il resto: toglile la condizione.",

  // Messaggi di «Chi approva» (politiche di approvazione, configurazione delegata).
  "errors.validation.who_approves.independent":
    "Per la verifica indipendente scegli un passo del piano con una firma tra persone, gruppi o incarichi.",
  "errors.approval.policy_changed":
    "Qualcun altro ha modificato chi approva mentre lavoravi: ricarica la pagina e rifai la modifica.",
  "errors.validation.who_approves.rules_count": "Servono da 1 a {max} soglie.",
  "errors.validation.who_approves.no_thresholds": "Qui non si usano soglie: un solo elenco di passi vale sempre.",
  "errors.validation.who_approves.threshold_kind":
    "Soglia {rule}: qui le soglie si scrivono su un altro valore (l'importo oppure il livello di rischio).",
  "errors.validation.who_approves.threshold_empty": "Soglia {rule}: nessun valore la fa scattare.",
  "errors.validation.who_approves.no_steps": "Soglia {rule}: serve almeno un passo di approvazione.",
  "errors.validation.who_approves.automatic_area":
    "Regola {rule}: «Nessuna firma» si può scegliere solo per i cancelli di fase dei progetti.",
  "errors.validation.who_approves.automatic_steps":
    "Regola {rule}: con «Nessuna firma» non si indica chi firma. Scegli una delle due cose.",
  "errors.validation.who_approves.too_many_steps": "Soglia {rule}: al massimo {max} passi.",
  "errors.validation.who_approves.step_empty":
    "Soglia {rule}, passo {step}: scegli da 1 a {max} persone, ruoli o organi.",
  "errors.validation.who_approves.approver_choice":
    "Soglia {rule}, passo {step}: ogni approvatore è una persona, un ruolo o un organo.",
  "errors.validation.who_approves.role_unknown": "Soglia {rule}, passo {step}: il ruolo «{role}» non esiste più.",
  "errors.validation.who_approves.body_unknown": "Soglia {rule}, passo {step}: nessun organo attivo «{body}».",
  "errors.validation.who_approves.member_unknown":
    "Soglia {rule}, passo {step}: la persona scelta non c'è o non è attiva.",
  "errors.validation.who_approves.threshold_order":
    "La soglia {rule} non scatta mai: quelle prima coprono già i suoi valori. Mettile in ordine crescente.",
  "errors.validation.who_approves.uncovered":
    "Alcuni valori restano senza soglia: l'ultima deve valere per tutto il resto («Oltre»).",
  "errors.validation.who_approves.outcome_phase": "La fase «{phase}» non esiste nel processo.",
  "errors.validation.who_approves.stage_not_creatable": "Questo iter di approvazione non si crea da qui ({stage}).",

  // Messaggi di «Chi può farlo» (internal/api/responsibilities/who_does_what.go).
  "errors.validation.who_can.perm": "Permesso sconosciuto: non si può dire chi lo ha.",

  // Errori dei comandi per cambiare ciò che si vede (conformità gestibile).
  "errors.validation.devsecops.campaign_closed_edit": "Una campagna chiusa non si modifica: aprine una nuova.",
  "errors.validation.risk.fix_reason": "Spiega perché si corregge: resta nella storia.",
  "errors.validation.risk.fix_not_sent": "Si corregge solo un invio già registrato.",
  "errors.validation.risk.fix_nothing": "Non è cambiato niente: modifica la data, il protocollo o il canale.",
  "errors.validation.risk.reopen_not_waived": "Si torna indietro solo da una notifica dichiarata non dovuta.",
  "errors.validation.problems.not_work": "Si collega un lavoro del team: task, storia, bug o epic.",
  "errors.validation.problems.already_linked": "Questo lavoro è già collegato al problema.",
  "errors.validation.problems.unlink_not_work": "Si toglie solo il collegamento a un lavoro.",
  "errors.validation.grc.evidence_auto_locked": "Un'evidenza automatica non si modifica: la rifà chi la invia.",
  "errors.validation.grc.evidence_signed_locked":
    "L'evidenza è già approvata e firmata: revocala e carica quella giusta.",
  "errors.validation.grc.evidence_closed_locked":
    "Un'evidenza respinta o revocata non si modifica: caricane una nuova.",
  "errors.validation.grc.evidence_nothing": "Non è cambiato niente.",
  "errors.validation.audit.control_has_work": {
    one: "{count} controllo ha già campioni, esami, richieste o rilievi: non si toglie dall'incarico.",
    other: "{count} controlli hanno già campioni, esami, richieste o rilievi: non si tolgono dall'incarico.",
  },
  "errors.validation.audit.nothing_changed": "Non è cambiato niente.",

  // Errori dell'identità aziendale e della chiusura della scalata (internal/platform/admin).
  "errors.admin.escalation":
    "Operazione non consentita: servono permessi che non hai. Si possono dare (e togliere) solo ruoli che si hanno.",
  "errors.group.idp_managed":
    "Il gruppo è governato dall'IdP aziendale: l'appartenenza si cambia nell'IdP, non in Regia.",
  "errors.group.unit_managed": "Le persone di questo gruppo arrivano da un reparto: si aggiungono e si tolgono lì.",
  "errors.group.unit_admin":
    "Un gruppo che amministra l'organizzazione non può prendere le persone da un reparto: chi gestisce il reparto deciderebbe chi amministra.",
  "errors.validation.idp.claim":
    "Nome o percorso del campo non valido. Esempi: groups, realm_access.roles, groups[].name.",
  "errors.validation.groups.csv_empty": "Il file è vuoto o non si legge.",
  "errors.validation.groups.csv_header": "Nella prima riga serve la colonna «gruppo».",
  "errors.validation.groups.csv_row": "La riga {row} del file non si legge.",
  "errors.validation.groups.csv_too_many": "Al massimo {max} gruppi per file.",
  "errors.validation.groups.csv_changed": "Il file è diverso da quello visto in anteprima: sceglilo di nuovo.",
  "errors.validation.groups.csv_errors": "Ci sono righe con errori: correggi il file e sceglilo di nuovo.",
  "errors.validation.groups.name_missing": "Manca il nome del gruppo.",
  "errors.validation.groups.two_sources": "Scegli una provenienza sola: gruppo aziendale o reparto.",
  "errors.validation.groups.role_unknown": "Non c'è un ruolo che si chiama «{role}».",
  "errors.validation.groups.unit_unknown": "Non c'è un reparto che si chiama «{unit}».",
  "errors.idp.group_scim": "Il gruppo arriva da SCIM: lo toglie l'IdP.",
  "errors.idp.mapping_exists": "La mappatura c'è già.",
  "errors.scim.too_many_tokens": "Al massimo 5 token SCIM attivi: revocane uno.",

  // Errori del collegamento delle app con OAuth (internal/api/oauth/oauth.go).
  "errors.oauth.request_not_found": "Richiesta di collegamento inesistente o scaduta: ricomincia dall'app.",
  "errors.oauth.disabled": "Il collegamento delle app con OAuth è spento in questa istanza.",
  "errors.oauth.tenant_unavailable": "In questa organizzazione il collegamento delle app non è disponibile.",
  "errors.oauth.csrf": "Modulo del consenso non valido: ricarica la pagina.",
  "errors.oauth.too_many_grants": "Hai già 50 app collegate: scollegane qualcuna dal profilo.",
  "errors.oauth.grant_not_found": "App collegata inesistente o già scollegata.",
  "errors.oauth.invalid_request": "Richiesta di collegamento non valida: ricomincia dall'app.",
  "errors.oauth.client_not_found": "App inesistente o già revocata.",

  // Errori della Vista DPO: trattamenti, DPIA e notifica delle violazioni.
  "errors.validation.privacy.name_required": "Serve un nome per il trattamento.",
  "errors.validation.privacy.dpia_approved": "La DPIA è approvata: riaprila per modificarla.",
  "errors.validation.privacy.dpia_incomplete":
    "Per metterla in revisione servono la descrizione e la valutazione dei rischi.",
  "errors.validation.privacy.dpia_opinion_required": "Per approvarla serve il parere del DPO.",
  "errors.validation.privacy.dpia_transition": "Da questo stato non si può passare a quello richiesto.",
  "errors.validation.privacy.reason_required": "Indica perché la notifica non è dovuta.",
  "errors.validation.privacy.notified_future": "La notifica non può essere nel futuro.",

  // Errori delle schede dei progetti gestibili: richiesta tolta, deliverable modificato, epic collegata, autore del documento.
  "errors.validation.projects.request_origin_started":
    "La richiesta {request} ha dato origine al progetto e {count} work package nati dai suoi impatti sono già avviati: non si toglie.",
  "errors.validation.projects.removal_asked": "{key} chiede già di togliere questa voce: aspetta la decisione.",
  "errors.validation.projects.removal_change_open":
    "Il progetto ha già una modifica aperta ({key}): aspetta la decisione o ritirala, poi togli la voce.",
  "errors.validation.projects.item_has_proofs":
    "Ci sono SAL o deliverable già consegnati: non si elimina, si annulla dalla testata.",
  "errors.validation.projects.deliverable_edit_status": "Si modifica solo un deliverable ancora da consegnare.",
  "errors.validation.work.epic_already_here": "L'epic {epic} è già di questo work package.",
  "errors.validation.work.epic_other_wp": "L'epic {epic} è già del work package {work_package}: si stacca da lì prima.",
  "errors.validation.work.epic_has_parent": "L'epic {epic} dipende già da {parent}.",
  "errors.validation.work.epic_detach_impact": "L'epic {epic} nasce dall'impatto della richiesta: non si stacca.",
  "errors.validation.work.epic_confidential": "Un elemento riservato non si collega: chiedi all'amministratore.",
  "errors.validation.docplan.author_one": "Scegli una persona oppure un gruppo.",
  "errors.validation.docplan.author_status": "L'autore si cambia finché il documento non è approvato.",
  "errors.validation.docplan.author_inactive": "Questa persona non è attiva: scegline un'altra.",
  "errors.validation.docplan.author_group": "Il gruppo indicato non esiste.",

  // Errori dei «quattro occhi» (internal/engine/config/four_eyes.go, internal/api/configuration/four_eyes.go).
  "errors.four_eyes.closed": "La modifica è già stata decisa o ritirata.",
  "errors.four_eyes.stale":
    "L'oggetto è cambiato dopo che la modifica era stata preparata, quindi non vale più. Va preparata di nuovo.",
  "errors.validation.four_eyes.kind": "Questa modifica sensibile non esiste.",
  "errors.validation.four_eyes.payload": "La proposta non si riesce a leggere. Preparala di nuovo.",

  // Messaggi di validazione dei responsabili della configurazione (internal/engine/config/config_owner.go).
  "errors.validation.config_owners.area": "Scegli un'area valida.",
  "errors.validation.config_owners.kind": "Questa area non ha quel tipo di oggetto.",
  "errors.validation.config_owners.key": "Scegli un oggetto, oppure lascia tutta l'area.",
  "errors.validation.config_owners.owner": "Scegli un gruppo, una persona o un'unità, uno solo.",

  // Messaggi di validazione della riservatezza (internal/engine/visibility/confidentiality.go).
  "errors.validation.confidential_inherited": "La riservatezza viene dalla richiesta madre: si cambia da lì.",
  "errors.validation.group_not_found": "Il gruppo indicato non esiste.",

  // Errori delle capacità dei ruoli: chi nomina un ruolo (internal/api/elements/stakeholders_nomina.go).
  "errors.validation.stakeholders.not_appointer":
    "Questo ruolo lo assegna solo chi è indicato nella configurazione del ruolo (e l'amministratore).",

  // Errori dell'editor dei ruoli nella scheda (internal/api/elements/stakeholders.go).
  "errors.validation.stakeholder_holder": "Indica una persona o un gruppo.",
  "errors.validation.stakeholder_confidential":
    "La richiesta ha l'accesso ristretto e chi hai scelto non la vede: aggiungilo prima in «Chi la vede».",

  // Messaggi di validazione dei sostituti per assenza (internal/engine/approval/substitutes.go).
  "errors.validation.delegation.self": "Non puoi essere il sostituto di te stesso: scegli un'altra persona.",
  "errors.validation.delegation.member_inactive": "{name} non è attivo in Regia: scegli un'altra persona.",
  "errors.validation.delegation.not_eligible": "{name} non può fare da sostituto: usa solo il portale o è un servizio.",
  "errors.validation.delegation.dates": "L'ultimo giorno viene prima del primo: controlla le date.",
  "errors.validation.delegation.past": "Il periodo è già finito: scegli date da oggi in poi.",
  "errors.validation.delegation.too_long": "Il periodo è troppo lungo: al massimo un anno ({max} giorni).",
  "errors.validation.delegation.overlap":
    "In quei giorni c'è già un sostituto: {name}, dal {from} al {to}. Revoca quello o cambia le date.",
  "errors.validation.delegation.cycle":
    "{name} è assente dal {from} al {to} e il suo sostituto è proprio chi ora si assenta: due persone non possono sostituirsi a vicenda nello stesso periodo.",
  "errors.validation.delegation.chain":
    "{name} è assente dal {from} al {to} (lo sostituisce {substitute}): scegli un'altra persona o cambia le date.",
  "errors.validation.delegation.ended": "Questa sostituzione è già finita: non c'è niente da revocare.",
} satisfies Source;
