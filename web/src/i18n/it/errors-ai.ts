import type { Source } from "../types";

export default {
  // Errori dell'analisi all'invio della richiesta.
  "errors.ai.risk_option_gone": "La categoria proposta non è più fra quelle configurate.",

  // Errori del GRC assistito.
  "errors.ai.grc_map_subject": "Indica un'evidenza oppure un controllo.",
  "errors.ai.grc_kind_invalid": "Tipo di documento sconosciuto: policy o runbook.",
  "errors.ai.grc_source_invalid": "La bozza nasce da un controllo, da un rischio o da un requisito normativo.",
  "errors.validation.grc.evidence_not_linkable": "Un'evidenza respinta o revocata non si collega.",
  "errors.validation.risk.notification_not_dora": "Il modello DORA vale solo per le notifiche dello schema DORA.",

  // Errori degli impatti proposti dall'AI.
  "errors.ai.impacts_request_only": "Gli impatti si propongono per una richiesta.",
  "errors.ai.backtest_limit": "Al massimo 100 richieste per prova.",
  "errors.validation.demand.ai_impacts_nothing": "Scegli almeno una proposta da creare o da scartare.",

  // Errori dell'AI (server MCP, streaming dell'assistente).
  "errors.ai.mcp_disabled":
    "Il server MCP non è acceso in questa organizzazione: lo accende chi la amministra, in Configurazione → Intelligenza artificiale.",
  "errors.ai.stream_interrupted": "La risposta si è interrotta prima della fine: riprova.",
  "errors.auth.token_required": "Serve un token API: Authorization: Bearer seguito dal token.",

  // Errori dell'AI (internal/ai/cloud.go).
  "errors.ai.region_invalid":
    "Regione non valida: per AWS per esempio eu-central-1, per Google Cloud europe-west8, eu o global.",
  "errors.ai.project_invalid": "ID del progetto Google Cloud non valido.",
  "errors.ai.fields_invalid": "Elenco del form non valido.",

  // Errori dei questionari precompilati dall'AI.
  "errors.ai.questionnaire_nothing": "In questa sezione non ci sono domande senza risposta da proporre.",
  "errors.validation.reviews.section_unknown": "Sezione inesistente in questo modello.",
  "errors.validation.reviews.section_hidden": "La sezione non si vede con le risposte date.",
  "errors.validation.reviews.ai_decisions_count": "Da 1 a 200 decisioni per volta.",
  "errors.validation.reviews.ai_proposal_gone":
    "La proposta non c'è più: la domanda ha già una risposta o è stata riproposta.",
  "errors.validation.reviews.ai_proposal_empty": "La proposta non ha un valore: rispondi a mano.",

  // Errori dell'AI: ragionamento configurabile (internal/ai/settings.go).
  "errors.ai.reasoning_invalid": "Ragionamento non valido: automatico, basso, medio o alto.",

  // Errori dell'AI (assistente nella scheda, conteggio dei token).
  "errors.ai.brief_timeout": "Tempo massimo di generazione superato.",
  "errors.ai.brief_invalid": "Estratti o riferimenti non validi.",
  "errors.ai.brief_incomplete": "Proposta incompleta. Riduci il testo e riprova.",
  "errors.ai.budget_insufficient":
    "Il budget mensile dell'AI non basta per questa richiesta: prova con meno testo o aspetta il mese prossimo. Tutto il resto funziona come sempre.",
  "errors.ai.card_action_invalid": "Azione dell'assistente sconosciuta.",
  "errors.ai.discovery_budget":
    "Questa Discovery ha raggiunto la spesa massima del mese. Si continua a mano, oppure chi la gestisce alza il limite in «Incontri e materiale».",
  "errors.ai.discovery_answer": "La risposta dell’AI non era utilizzabile. Riprova.",
  "errors.ai.interview_answer": "La risposta dell’AI non era utilizzabile. Riprova.",
  "errors.ai.interview_limit":
    "Questa conversazione è arrivata al limite. La richiesta è salva: continua a scriverla a mano.",
  "errors.ai.draft_invalid": "Tipo di bozza sconosciuto: commento, risposta o descrizione.",
  "errors.ai.draft_empty": "La bozza è vuota.",
  "errors.ai.hint_invalid": "Indicazioni troppo lunghe: al massimo 500 caratteri.",
  "errors.ai.links_invalid": "Indica da uno a dieci collegamenti.",
  "errors.ai.title_invalid": "Scrivi un titolo di almeno 3 caratteri.",
  "errors.ai.type_invalid": "Tipo di elemento sconosciuto.",
  "errors.ai.proposal_invalid": "Non si può inserire: l'elemento non esiste, non è visibile o non lo puoi modificare.",

  // Errori delle story proposte dall'AI.
  "errors.ai.stories_epic_only": "Le story si propongono per un epic.",
  "errors.validation.work.ai_stories_nothing": "Scegli almeno una proposta da creare o da scartare.",
  "errors.validation.work.ai_story_title": "Il titolo della story è vuoto.",
  "errors.validation.work.ai_story_criteria": "I criteri di accettazione sono vuoti.",
  "errors.validation.work.ai_story_points": "I punti vanno da 0 (escluso) a 100.",

  // Errori della wiki personale.
  "errors.wiki.not_found": "Pagina non trovata: non esiste, è stata tolta o è di un'altra persona.",
  "errors.wiki.conflict":
    "La pagina è cambiata nel frattempo (forse l'ha aggiornata l'assistente): ricaricala e riprova.",
  "errors.wiki.not_owner": "La pagina è di un'altra persona: puoi solo leggerla.",
  "errors.wiki.title_invalid": "Scrivi un titolo (al massimo 120 caratteri).",
  "errors.wiki.title_taken": "Hai già una pagina con questo titolo.",
  "errors.wiki.body_invalid": "Testo troppo lungo: al massimo 50000 caratteri.",
  "errors.wiki.too_many": "La wiki ha già 200 pagine: togline qualcuna.",
  "errors.wiki.version_invalid": "Versione inesistente o non più conservata.",
  "errors.wiki.undo_not_latest":
    "Si annulla solo l'ultima modifica della pagina: per le precedenti ripristina una versione dalla storia.",
  "errors.wiki.add_invalid": "Indica un elemento oppure un testo da aggiungere.",
  "errors.wiki.text_invalid": "Testo troppo lungo: al massimo 8000 caratteri.",
  "errors.wiki.space_required": "Scegli lo spazio Knowledge.",
  "errors.wiki.no_member": "La wiki è di chi lavora nell'organizzazione.",
  "errors.wiki.share_empty": "Scegli almeno una persona o un gruppo.",
  "errors.wiki.share_self": "La pagina è già tua: scegli altre persone.",
  "errors.wiki.share_member_invalid": "Persona inesistente o non attiva.",
  "errors.wiki.share_requester":
    "I richiedenti del portale non leggono la wiki: scegli chi lavora nell'organizzazione.",
  "errors.wiki.share_group_invalid": "Gruppo inesistente.",
  "errors.wiki.share_too_many": "Al massimo 100 persone e gruppi per pagina: usa un gruppo.",
  "errors.ai.wiki_running": "L'aggiornamento della wiki è già in corso.",
  "errors.ai.wiki_no_tools":
    "Il modello della wiki non sa usare gli strumenti: chi amministra l'organizzazione deve sceglierne un altro.",

  // Errori dell'AI (internal/ai, internal/api/ai/ai.go).
  "errors.ai.disabled": "L'AI non è attiva in questa organizzazione.",
  "errors.ai.not_configured":
    "Manca il modello: chi amministra l'organizzazione deve completare le impostazioni dell'AI.",
  "errors.ai.budget_exhausted": "Il budget mensile dell'AI è esaurito: tutto il resto funziona come sempre.",
  "errors.ai.not_found": "Non trovato.",
  "errors.ai.forbidden": "Operazione non consentita.",
  "errors.ai.provider_unknown": "Scegli un fornitore tra quelli configurati.",
  "errors.ai.model_required": "Scegli il modello del livello.",
  "errors.ai.enable_needs_model": "Per accendere l'AI serve almeno il modello di un livello.",
  "errors.ai.retention_range": "La conservazione va da 1 a 3650 giorni.",
  "errors.ai.budget_range": "Il budget va lasciato vuoto o maggiore di zero.",
  "errors.ai.feature_unknown": "Funzione sconosciuta.",
  "errors.ai.route_invalid": "Per spostare una funzione scegli un livello, oppure fornitore e modello.",
  "errors.ai.kind_unknown": "Tipo di fornitore non disponibile.",
  "errors.ai.kind_unavailable": "Il tipo di fornitore non è disponibile in questa installazione.",
  "errors.ai.name_required": "Serve un nome (al massimo 80 caratteri).",
  "errors.ai.base_url_invalid": "Indirizzo del servizio non valido.",
  "errors.ai.key_invalid": "Chiave non valida.",
  "errors.ai.key_required": "Serve la chiave del fornitore.",
  "errors.ai.key_unreadable": "La chiave salvata non si legge più: inseriscila di nuovo.",
  "errors.ai.too_many_models": "Al massimo 100 modelli.",
  "errors.ai.too_many_providers": "Al massimo 20 fornitori.",
  "errors.ai.price_range": "Prezzo per milione di token tra 0 e 10000 dollari.",
  "errors.ai.provider_in_use": "Il fornitore è usato da un livello o da una funzione: cambiali prima di toglierlo.",
  "errors.ai.test_cases_story_only": "I casi di test si propongono per una story.",
  "errors.ai.month_invalid": "Mese non valido.",
  "errors.ai.yield_days_invalid": "Periodo non valido: 30, 90 o 365 giorni.",
  "errors.ai.items_invalid": "Scegli al massimo 8 elementi.",
  "errors.ai.question_invalid": "Scrivi una domanda (al massimo 4000 caratteri).",
  "errors.ai.proposal_decided": "La proposta è già stata decisa.",
  "errors.ai.provider_changed": "Le impostazioni del fornitore AI sono cambiate. Ricaricale e ripeti la prova.",
  "errors.ai.provider_billing": "Chiedi all’amministratore di verificare credito e fatturazione del fornitore AI.",
  "errors.ai.provider_down":
    "Il servizio AI in questo momento non risponde: forse il computer che lo ospita è spento. Non hai perso niente, riprova fra poco.",
  "errors.ai.timeout": "Il modello ci ha messo troppo e si è fermato. Riprova, magari con meno testo.",
  "errors.ai.provider_error": "Il fornitore del modello ha risposto con un errore ({reason}).",
} satisfies Source;
