// Vulnerabilità: operazioni fuori produzione (pages/vulnerabilities/Operations.tsx e
// AllowedActions.tsx; internal/modules/devsecops/ops/ops.go e opsview.go).
import type { Source } from "../types";

export default {
  // La vista e la cronologia.
  "vulnerabilities.op.vista": "Operazioni",
  "vulnerabilities.op.elenco": "Cronologia delle operazioni",
  "vulnerabilities.op.spiega":
    "Le azioni che Regia ha avviato nel CI su richiesta: solo quelle consentite dalla sicurezza, mai in produzione. Ogni richiesta resta qui, anche quelle respinte o fermate.",
  "vulnerabilities.op.n_operations": { one: "{count} operazione", other: "{count} operazioni" },
  "vulnerabilities.op.nessuna": "Nessuna operazione con questi filtri.",
  "vulnerabilities.op.none_ever":
    "Nessuna operazione ancora. Qui resta la storia di quello che Regia avvia nel CI su richiesta: «Rilancia l'analisi» dalla tabella dei servizi, «Prepara la correzione» da una vulnerabilità.",
  "vulnerabilities.op.filtro.titolo": "Stato delle operazioni",
  "vulnerabilities.op.filtro.all": "Tutte",
  "vulnerabilities.op.filtro.active": "In corso",
  "vulnerabilities.op.filtro.succeeded": "Riuscite",
  "vulnerabilities.op.filtro.failed": "Fallite",
  "vulnerabilities.op.filtro.stopped": "Fermate",
  "vulnerabilities.op.filtro.tipo": "Azione",
  "vulnerabilities.op.requested_on": "Richiesta il {day}",
  "vulnerabilities.op.closed_on": "chiusa il {day}",
  "vulnerabilities.op.open_execution": "Apri l'esecuzione nel CI",
  "vulnerabilities.op.no_news": "(nessuna notizia da ore)",

  // I tipi di azione.
  "vulnerabilities.op.tipo.rescan": "Rilancia l'analisi",
  "vulnerabilities.op.terze_parti": "Software di terze parti: si corregge aggiornando il prodotto.",
  "vulnerabilities.op.tipo.prepare_fix": "Prepara la correzione",
  "vulnerabilities.op.tipo.renovate": "Aggiornamenti con Renovate",
  "vulnerabilities.op.azione.aiuto.renovate":
    "Avvia il workflow del repository che agisce sul cruscotto di Renovate, senza che Regia scriva nel repository. Riceve regia_operation (il codice OP-n) e task: check (cerca aggiornamenti) oppure approve (apre la proposta di un aggiornamento in attesa), con update_branch, il ramo di Renovate.",
  "vulnerabilities.rnv.azione.cerca": "Cerca aggiornamenti",
  "vulnerabilities.rnv.azione.proposta": "Chiedi la proposta",
  "vulnerabilities.rnv.azione.not_configured":
    "Per questo servizio manca l'azione «Aggiornamenti con Renovate»: si configura in Configurazione → Vulnerabilità → Azioni nel CI.",

  // Gli stati e i motivi.
  "vulnerabilities.op.stato.checking": "In verifica",
  "vulnerabilities.op.stato.running": "In corso",
  "vulnerabilities.op.stato.succeeded": "Riuscita",
  "vulnerabilities.op.stato.failed": "Fallita",
  "vulnerabilities.op.stato.blocked": "Bloccata",
  "vulnerabilities.op.stato.rejected": "Respinta",
  "vulnerabilities.op.motivo.production": "Verso la produzione: passa solo dal cancello di rilascio",
  "vulnerabilities.op.motivo.rate_service": "Troppe richieste per il servizio in un'ora",
  "vulnerabilities.op.motivo.rate_tenant": "Troppe richieste per l'organizzazione in un'ora",
  "vulnerabilities.op.motivo.sha_changed": "Il file del workflow è cambiato: va riapprovato",
  "vulnerabilities.op.motivo.engine_error": "Il CI non ha accettato l'avvio",
  "vulnerabilities.op.motivo.ci": "Il correttore ha segnalato un problema",
  "vulnerabilities.op.via.team": "dal team",
  "vulnerabilities.op.via.security": "dalla sicurezza",
  "vulnerabilities.op.via.supplier": "dal fornitore",

  // Il pulsante e la conferma.
  "vulnerabilities.op.spento.read_only": "Regia qui può solo leggere: manca la credenziale per avviare.",
  "vulnerabilities.op.spento.unapproved": "In attesa che la sicurezza approvi l'azione.",
  "vulnerabilities.op.spento.blocked": "Il file del workflow è cambiato: serve una nuova approvazione della sicurezza.",
  "vulnerabilities.op.spento.forbidden": "Possono avviarla il team dell'applicazione e la sicurezza.",
  "vulnerabilities.op.conferma.rescan":
    "Regia chiede al CI di rilanciare l'analisi di {service} con l'azione «{action}».",
  "vulnerabilities.op.conferma.prepare_fix":
    "Regia chiede al CI di preparare la correzione su {service} con l'azione «{action}». La correzione arriva come proposta da rivedere e viene giudicata come le altre.",
  "vulnerabilities.op.conferma.out_of_production":
    "L'azione gira sul ramo fissato dalla sicurezza e non tocca la produzione. Se la stessa richiesta è già in corso, Regia non ne avvia un'altra.",
  "vulnerabilities.op.conferma.in_progress": "È già in corso {code}: confermando la ritrovi senza avviarne un'altra.",
  "vulnerabilities.op.conferma.vedi": "Aprila",
  "vulnerabilities.op.conferma.ripetibile":
    "La richiesta {code} non dà notizie da più di 6 ore: se vuoi, puoi ripeterla. Prima di allora una richiesta uguale non ne avvia un'altra.",
  "vulnerabilities.op.already_asked": "Già chiesta ({code}): aspetta l'esito.",
  "vulnerabilities.op.ripetibile": "{code} non dà notizie da più di 6 ore: puoi ripeterla.",
  "vulnerabilities.op.conferma.start": "Avvia",
  "vulnerabilities.op.esito.started": "Richiesta {code} avviata.",
  "vulnerabilities.op.esito.already": "Era già in corso: {code}.",

  // I dettagli tecnici.
  "vulnerabilities.op.tech.titolo": "Dettagli tecnici",
  "vulnerabilities.op.tech.action": "Azione",
  "vulnerabilities.op.tech.engine": "Motore",
  "vulnerabilities.op.tech.environment": "Ambiente",
  "vulnerabilities.op.tech.sha": "SHA del file",
  "vulnerabilities.op.tech.run_id": "Esecuzione",
  "vulnerabilities.op.tech.expected_ref": "Ramo atteso",
  "vulnerabilities.op.tech.detail": "Messaggio",

  // Configurazione: azioni consentite.
  "vulnerabilities.op.azioni.titolo": "Azioni consentite",
  "vulnerabilities.op.azioni.spiega":
    "Le sole azioni che Regia può avviare nel CI, fuori produzione. Per ognuna fissi il file del workflow e il ramo; chi la chiede sceglie solo il servizio o la vulnerabilità. Il file si approva per contenuto: se cambia, l'azione si ferma finché non lo riapprovi.",
  "vulnerabilities.op.azioni.nessuna": "Nessuna azione consentita: Regia qui può solo leggere.",
  "vulnerabilities.op.azioni.add": "Aggiungi un'azione",
  "vulnerabilities.op.azioni.crea": "Crea l'azione",
  "vulnerabilities.op.azioni.read_only": "Le azioni consentite le gestisce la sicurezza.",
  "vulnerabilities.op.engine.simulated": "Simulato (solo dimostrazione)",
  "vulnerabilities.op.azione.stato.ready": "Pronta",
  "vulnerabilities.op.azione.stato.read_only": "Solo lettura",
  "vulnerabilities.op.azione.stato.unapproved": "Da approvare",
  "vulnerabilities.op.azione.stato.blocked": "File cambiato",
  "vulnerabilities.op.azione.stato.disabled": "Spenta",
  "vulnerabilities.op.azione.spiega.ready": "Si può avviare sui servizi dove il file è uno di quelli approvati.",
  "vulnerabilities.op.azione.spiega.read_only": "Manca la credenziale di avvio: Regia qui può solo leggere.",
  "vulnerabilities.op.azione.spiega.unapproved": "Verifica i file e approva il contenuto: fino ad allora non si avvia.",
  "vulnerabilities.op.azione.spiega.blocked": {
    one: "Su {count} servizio il file è cambiato: lì l'azione è ferma finché non approvi il nuovo contenuto.",
    other: "Su {count} servizi il file è cambiato: lì l'azione è ferma finché non approvi il nuovo contenuto.",
  },
  "vulnerabilities.op.azione.spiega.disabled": "Spenta: nessuno la può avviare.",
  "vulnerabilities.op.azione.tipo": "Azione",
  "vulnerabilities.op.azione.nome": "Nome",
  "vulnerabilities.op.azione.engine": "Motore",
  "vulnerabilities.op.azione.integrazione": "Integrazione",
  "vulnerabilities.op.azione.file": "File del workflow",
  "vulnerabilities.op.azione.ramo": "Ramo",
  "vulnerabilities.op.azione.credenziale": "Credenziale di avvio",
  "vulnerabilities.op.azione.credential_yes": "Impostata {when}",
  "vulnerabilities.op.azione.credential_no": "Non impostata",
  "vulnerabilities.op.azione.set_credential": "Credenziale di avvio",
  "vulnerabilities.op.azione.replace_credential": "Sostituisci la credenziale di avvio",
  "vulnerabilities.op.azione.credential_hint":
    "Separata da quella di lettura e con il solo permesso di avviare: Regia la conserva cifrata e non la mostra più.",
  "vulnerabilities.op.azione.drop_credential": "Togli la credenziale",
  "vulnerabilities.op.azione.approved_pl": "Contenuti approvati",
  "vulnerabilities.op.azione.none_approved": "Nessuno.",
  "vulnerabilities.op.azione.drop": "togli",
  "vulnerabilities.op.azione.to_approve": "Visti nei repository e non approvati",
  "vulnerabilities.op.azione.no_file": "Repository senza il file del workflow",
  "vulnerabilities.op.azione.no_file_explain":
    "In questi repository non c'è {file} sul ramo {ramo}, oppure l'integrazione non vede il repository: lì l'azione non si può avviare. Non è un errore. Se il servizio deve averla, aggiungi il file come negli altri repository e poi premi «Verifica i file»; se il repository non ha codice da analizzare (per esempio contiene solo un sito già pubblicato), non serve fare niente.",
  "vulnerabilities.op.azione.unread": "File che Regia non è riuscita a leggere",
  "vulnerabilities.op.azione.unread_explain":
    "Di solito è un problema di accesso: controlla nell'integrazione che il repository sia visibile e che la credenziale sia valida, poi premi «Verifica i file».",
  "vulnerabilities.op.azione.approva": "Approva",
  "vulnerabilities.op.azione.nota": "Nota per l'approvazione (facoltativa)",
  "vulnerabilities.op.azione.modifica": "Modifica",
  "vulnerabilities.op.azione.revisione": "Revisione del file simulato",
  "vulnerabilities.op.azione.review_hint":
    "Cambiarla equivale a cambiare il file: l'azione si ferma finché non approvi il nuovo contenuto.",
  "vulnerabilities.op.azione.salva": "Salva",
  "vulnerabilities.op.azione.turnOff": "Spegni",
  "vulnerabilities.op.azione.turnOn": "Accendi",
  "vulnerabilities.op.azione.verifica": "Verifica i file",
  "vulnerabilities.op.azione.verify_hint":
    "Legge il file in ogni repository e ne mostra il contenuto (lo SHA) da approvare.",

  // Configurazione: limiti.
  "vulnerabilities.op.limits.titolo": "Limiti",
  "vulnerabilities.op.limits.servizio": "Richieste all'ora per servizio",
  "vulnerabilities.op.limits.service_hint": "Oltre, la richiesta è respinta con il motivo.",
  "vulnerabilities.op.limits.organizzazione": "Richieste all'ora per l'organizzazione",
  "vulnerabilities.op.limits.organization_hint": "Tutte le azioni, su tutti i servizi.",
  "vulnerabilities.op.limits.finestra": "Minuti in cui una riuscita vale ancora",
  "vulnerabilities.op.limits.window_hint": "Chi chiede la stessa azione entro questo tempo ritrova quella riuscita.",
  "vulnerabilities.op.limits.salva": "Salva i limiti",
  "vulnerabilities.op.limits.saved": "Limiti salvati.",
} satisfies Source;
