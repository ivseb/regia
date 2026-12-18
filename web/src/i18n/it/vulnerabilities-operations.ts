// Vulnerabilità: operazioni fuori produzione (pages/vulnerabilities/Operations.tsx e
// AllowedActions.tsx; internal/modules/devsecops/ops.go e opsview.go).
import type { Source } from "../types";

export default {
  // La vista e la cronologia.
  "vulnerabilities.op.vista": "Operazioni",
  "vulnerabilities.op.elenco": "Cronologia delle operazioni",
  "vulnerabilities.op.spiega":
    "Le azioni che Regia ha avviato nel CI su richiesta: solo quelle consentite dalla sicurezza, mai in produzione. Ogni richiesta resta qui, anche quelle respinte o fermate.",
  "vulnerabilities.op.n_operazioni": { one: "{count} operazione", other: "{count} operazioni" },
  "vulnerabilities.op.nessuna": "Nessuna operazione con questi filtri.",
  "vulnerabilities.op.nessuna_mai":
    "Nessuna operazione ancora. Qui resta la storia di quello che Regia avvia nel CI su richiesta: «Rilancia l'analisi» dalla tabella dei servizi, «Prepara la correzione» da una vulnerabilità.",
  "vulnerabilities.op.filtro.titolo": "Stato delle operazioni",
  "vulnerabilities.op.filtro.all": "Tutte",
  "vulnerabilities.op.filtro.active": "In corso",
  "vulnerabilities.op.filtro.succeeded": "Riuscite",
  "vulnerabilities.op.filtro.failed": "Fallite",
  "vulnerabilities.op.filtro.stopped": "Fermate",
  "vulnerabilities.op.filtro.tipo": "Azione",
  "vulnerabilities.op.richiesta_il": "Richiesta il {day}",
  "vulnerabilities.op.chiusa_il": "chiusa il {day}",
  "vulnerabilities.op.apri_esecuzione": "Apri l'esecuzione nel CI",
  "vulnerabilities.op.senza_notizie": "(nessuna notizia da ore)",

  // I tipi di azione.
  "vulnerabilities.op.tipo.rescan": "Rilancia l'analisi",
  "vulnerabilities.op.terze_parti": "Software di terze parti: si corregge aggiornando il prodotto.",
  "vulnerabilities.op.tipo.prepare_fix": "Prepara la correzione",
  "vulnerabilities.op.tipo.renovate": "Aggiornamenti con Renovate",
  "vulnerabilities.op.azione.aiuto.renovate":
    "Avvia il workflow del repository che agisce sul cruscotto di Renovate, senza che Regia scriva nel repository. Riceve regia_operation (il codice OP-n) e task: check (cerca aggiornamenti) oppure approve (apre la proposta di un aggiornamento in attesa), con update_branch, il ramo di Renovate.",
  "vulnerabilities.rnv.azione.cerca": "Cerca aggiornamenti",
  "vulnerabilities.rnv.azione.proposta": "Chiedi la proposta",
  "vulnerabilities.rnv.azione.non_configurata":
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
  "vulnerabilities.op.conferma.fuori_produzione":
    "L'azione gira sul ramo fissato dalla sicurezza e non tocca la produzione. Se la stessa richiesta è già in corso, Regia non ne avvia un'altra.",
  "vulnerabilities.op.conferma.in_corso": "È già in corso {code}: confermando la ritrovi senza avviarne un'altra.",
  "vulnerabilities.op.conferma.vedi": "Aprila",
  "vulnerabilities.op.conferma.ripetibile":
    "La richiesta {code} non dà notizie da più di 6 ore: se vuoi, puoi ripeterla. Prima di allora una richiesta uguale non ne avvia un'altra.",
  "vulnerabilities.op.gia_chiesta": "Già chiesta ({code}): aspetta l'esito.",
  "vulnerabilities.op.ripetibile": "{code} non dà notizie da più di 6 ore: puoi ripeterla.",
  "vulnerabilities.op.conferma.avvia": "Avvia",
  "vulnerabilities.op.esito.avviata": "Richiesta {code} avviata.",
  "vulnerabilities.op.esito.gia": "Era già in corso: {code}.",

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
  "vulnerabilities.op.azioni.aggiungi": "Aggiungi un'azione",
  "vulnerabilities.op.azioni.crea": "Crea l'azione",
  "vulnerabilities.op.azioni.sola_lettura": "Le azioni consentite le gestisce la sicurezza.",
  "vulnerabilities.op.motore.simulated": "Simulato (solo dimostrazione)",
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
  "vulnerabilities.op.azione.motore": "Motore",
  "vulnerabilities.op.azione.integrazione": "Integrazione",
  "vulnerabilities.op.azione.file": "File del workflow",
  "vulnerabilities.op.azione.ramo": "Ramo",
  "vulnerabilities.op.azione.credenziale": "Credenziale di avvio",
  "vulnerabilities.op.azione.credenziale_si": "Impostata {when}",
  "vulnerabilities.op.azione.credenziale_no": "Non impostata",
  "vulnerabilities.op.azione.imposta_credenziale": "Credenziale di avvio",
  "vulnerabilities.op.azione.sostituisci_credenziale": "Sostituisci la credenziale di avvio",
  "vulnerabilities.op.azione.credenziale_hint":
    "Separata da quella di lettura e con il solo permesso di avviare: Regia la conserva cifrata e non la mostra più.",
  "vulnerabilities.op.azione.togli_credenziale": "Togli la credenziale",
  "vulnerabilities.op.azione.approvati": "Contenuti approvati",
  "vulnerabilities.op.azione.nessuno_approvato": "Nessuno.",
  "vulnerabilities.op.azione.togli": "togli",
  "vulnerabilities.op.azione.da_approvare": "Visti nei repository e non approvati",
  "vulnerabilities.op.azione.senza_file": "Repository senza il file del workflow",
  "vulnerabilities.op.azione.senza_file_spiega":
    "In questi repository non c'è {file} sul ramo {ramo}, oppure l'integrazione non vede il repository: lì l'azione non si può avviare. Non è un errore. Se il servizio deve averla, aggiungi il file come negli altri repository e poi premi «Verifica i file»; se il repository non ha codice da analizzare (per esempio contiene solo un sito già pubblicato), non serve fare niente.",
  "vulnerabilities.op.azione.non_letti": "File che Regia non è riuscita a leggere",
  "vulnerabilities.op.azione.non_letti_spiega":
    "Di solito è un problema di accesso: controlla nell'integrazione che il repository sia visibile e che la credenziale sia valida, poi premi «Verifica i file».",
  "vulnerabilities.op.azione.approva": "Approva",
  "vulnerabilities.op.azione.nota": "Nota per l'approvazione (facoltativa)",
  "vulnerabilities.op.azione.modifica": "Modifica",
  "vulnerabilities.op.azione.revisione": "Revisione del file simulato",
  "vulnerabilities.op.azione.revisione_hint":
    "Cambiarla equivale a cambiare il file: l'azione si ferma finché non approvi il nuovo contenuto.",
  "vulnerabilities.op.azione.salva": "Salva",
  "vulnerabilities.op.azione.spegni": "Spegni",
  "vulnerabilities.op.azione.accendi": "Accendi",
  "vulnerabilities.op.azione.verifica": "Verifica i file",
  "vulnerabilities.op.azione.verifica_hint":
    "Legge il file in ogni repository e ne mostra il contenuto (lo SHA) da approvare.",

  // Configurazione: limiti.
  "vulnerabilities.op.limiti.titolo": "Limiti",
  "vulnerabilities.op.limiti.servizio": "Richieste all'ora per servizio",
  "vulnerabilities.op.limiti.servizio_hint": "Oltre, la richiesta è respinta con il motivo.",
  "vulnerabilities.op.limiti.organizzazione": "Richieste all'ora per l'organizzazione",
  "vulnerabilities.op.limiti.organizzazione_hint": "Tutte le azioni, su tutti i servizi.",
  "vulnerabilities.op.limiti.finestra": "Minuti in cui una riuscita vale ancora",
  "vulnerabilities.op.limiti.finestra_hint": "Chi chiede la stessa azione entro questo tempo ritrova quella riuscita.",
  "vulnerabilities.op.limiti.salva": "Salva i limiti",
  "vulnerabilities.op.limiti.salvati": "Limiti salvati.",
} satisfies Source;
