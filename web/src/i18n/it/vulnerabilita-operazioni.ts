// Vulnerabilità, passo 4: operazioni fuori produzione (pages/vulnerabilita/Operazioni.tsx e
// AzioniConsentite.tsx; internal/modules/devsecops/ops.go e opsview.go).
import type { Source } from "../types";

export default {
  // La vista e la cronologia.
  "vulnerabilita.op.vista": "Operazioni",
  "vulnerabilita.op.elenco": "Cronologia delle operazioni",
  "vulnerabilita.op.spiega":
    "Le azioni che Regia ha avviato nel CI su richiesta: solo quelle consentite dalla sicurezza, mai in produzione. Ogni richiesta resta qui, anche quelle respinte o fermate.",
  "vulnerabilita.op.n_operazioni": { one: "{count} operazione", other: "{count} operazioni" },
  "vulnerabilita.op.nessuna": "Nessuna operazione con questi filtri.",
  "vulnerabilita.op.nessuna_mai":
    "Nessuna operazione ancora. Qui resta la storia di quello che Regia avvia nel CI su richiesta: «Rilancia l'analisi» dalla tabella dei servizi, «Prepara la correzione» da una vulnerabilità.",
  "vulnerabilita.op.filtro.titolo": "Stato delle operazioni",
  "vulnerabilita.op.filtro.all": "Tutte",
  "vulnerabilita.op.filtro.active": "In corso",
  "vulnerabilita.op.filtro.succeeded": "Riuscite",
  "vulnerabilita.op.filtro.failed": "Fallite",
  "vulnerabilita.op.filtro.stopped": "Fermate",
  "vulnerabilita.op.filtro.tipo": "Azione",
  "vulnerabilita.op.richiesta_il": "Richiesta il {day}",
  "vulnerabilita.op.chiusa_il": "chiusa il {day}",
  "vulnerabilita.op.apri_esecuzione": "Apri l'esecuzione nel CI",
  "vulnerabilita.op.senza_notizie": "(nessuna notizia da ore)",

  // I tipi di azione.
  "vulnerabilita.op.tipo.rescan": "Rilancia l'analisi",
  "vulnerabilita.op.terze_parti": "Software di terze parti: si corregge aggiornando il prodotto.",
  "vulnerabilita.op.tipo.prepare_fix": "Prepara la correzione",
  "vulnerabilita.op.tipo.renovate": "Aggiornamenti con Renovate",
  "vulnerabilita.op.azione.aiuto.renovate":
    "Avvia il workflow del repository che agisce sul cruscotto di Renovate, senza che Regia scriva nel repository. Riceve regia_operation (il codice OP-n) e task: check (cerca aggiornamenti) oppure approve (apre la proposta di un aggiornamento in attesa), con update_branch, il ramo di Renovate.",
  "vulnerabilita.rnv.azione.cerca": "Cerca aggiornamenti",
  "vulnerabilita.rnv.azione.proposta": "Chiedi la proposta",
  "vulnerabilita.rnv.azione.non_configurata":
    "Per questo servizio manca l'azione «Aggiornamenti con Renovate»: si configura in Configurazione → Vulnerabilità → Azioni nel CI.",

  // Gli stati e i motivi.
  "vulnerabilita.op.stato.checking": "In verifica",
  "vulnerabilita.op.stato.running": "In corso",
  "vulnerabilita.op.stato.succeeded": "Riuscita",
  "vulnerabilita.op.stato.failed": "Fallita",
  "vulnerabilita.op.stato.blocked": "Bloccata",
  "vulnerabilita.op.stato.rejected": "Respinta",
  "vulnerabilita.op.motivo.production": "Verso la produzione: passa solo dal cancello di rilascio",
  "vulnerabilita.op.motivo.rate_service": "Troppe richieste per il servizio in un'ora",
  "vulnerabilita.op.motivo.rate_tenant": "Troppe richieste per l'organizzazione in un'ora",
  "vulnerabilita.op.motivo.sha_changed": "Il file del workflow è cambiato: va riapprovato",
  "vulnerabilita.op.motivo.engine_error": "Il CI non ha accettato l'avvio",
  "vulnerabilita.op.motivo.ci": "Il correttore ha segnalato un problema",
  "vulnerabilita.op.via.team": "dal team",
  "vulnerabilita.op.via.security": "dalla sicurezza",
  "vulnerabilita.op.via.supplier": "dal fornitore",

  // Il pulsante e la conferma.
  "vulnerabilita.op.spento.read_only": "Regia qui può solo leggere: manca la credenziale per avviare.",
  "vulnerabilita.op.spento.unapproved": "In attesa che la sicurezza approvi l'azione.",
  "vulnerabilita.op.spento.blocked": "Il file del workflow è cambiato: serve una nuova approvazione della sicurezza.",
  "vulnerabilita.op.spento.forbidden": "Possono avviarla il team dell'applicazione e la sicurezza.",
  "vulnerabilita.op.conferma.rescan":
    "Regia chiede al CI di rilanciare l'analisi di {service} con l'azione «{action}».",
  "vulnerabilita.op.conferma.prepare_fix":
    "Regia chiede al CI di preparare la correzione su {service} con l'azione «{action}». La correzione arriva come proposta da rivedere e viene giudicata come le altre.",
  "vulnerabilita.op.conferma.fuori_produzione":
    "L'azione gira sul ramo fissato dalla sicurezza e non tocca la produzione. Se la stessa richiesta è già in corso, Regia non ne avvia un'altra.",
  "vulnerabilita.op.conferma.in_corso": "È già in corso {code}: confermando la ritrovi senza avviarne un'altra.",
  "vulnerabilita.op.conferma.vedi": "Aprila",
  "vulnerabilita.op.conferma.ripetibile":
    "La richiesta {code} non dà notizie da più di 6 ore: se vuoi, puoi ripeterla. Prima di allora una richiesta uguale non ne avvia un'altra.",
  "vulnerabilita.op.gia_chiesta": "Già chiesta ({code}): aspetta l'esito.",
  "vulnerabilita.op.ripetibile": "{code} non dà notizie da più di 6 ore: puoi ripeterla.",
  "vulnerabilita.op.conferma.avvia": "Avvia",
  "vulnerabilita.op.esito.avviata": "Richiesta {code} avviata.",
  "vulnerabilita.op.esito.gia": "Era già in corso: {code}.",

  // I dettagli tecnici.
  "vulnerabilita.op.tech.titolo": "Dettagli tecnici",
  "vulnerabilita.op.tech.action": "Azione",
  "vulnerabilita.op.tech.engine": "Motore",
  "vulnerabilita.op.tech.environment": "Ambiente",
  "vulnerabilita.op.tech.sha": "SHA del file",
  "vulnerabilita.op.tech.run_id": "Esecuzione",
  "vulnerabilita.op.tech.expected_ref": "Ramo atteso",
  "vulnerabilita.op.tech.detail": "Messaggio",

  // Configurazione: azioni consentite.
  "vulnerabilita.op.azioni.titolo": "Azioni consentite",
  "vulnerabilita.op.azioni.spiega":
    "Le sole azioni che Regia può avviare nel CI, fuori produzione. Per ognuna fissi il file del workflow e il ramo; chi la chiede sceglie solo il servizio o la vulnerabilità. Il file si approva per contenuto: se cambia, l'azione si ferma finché non lo riapprovi.",
  "vulnerabilita.op.azioni.nessuna": "Nessuna azione consentita: Regia qui può solo leggere.",
  "vulnerabilita.op.azioni.aggiungi": "Aggiungi un'azione",
  "vulnerabilita.op.azioni.crea": "Crea l'azione",
  "vulnerabilita.op.azioni.sola_lettura": "Le azioni consentite le gestisce la sicurezza.",
  "vulnerabilita.op.motore.simulated": "Simulato (solo dimostrazione)",
  "vulnerabilita.op.azione.stato.ready": "Pronta",
  "vulnerabilita.op.azione.stato.read_only": "Solo lettura",
  "vulnerabilita.op.azione.stato.unapproved": "Da approvare",
  "vulnerabilita.op.azione.stato.blocked": "File cambiato",
  "vulnerabilita.op.azione.stato.disabled": "Spenta",
  "vulnerabilita.op.azione.spiega.ready": "Si può avviare sui servizi dove il file è uno di quelli approvati.",
  "vulnerabilita.op.azione.spiega.read_only": "Manca la credenziale di avvio: Regia qui può solo leggere.",
  "vulnerabilita.op.azione.spiega.unapproved": "Verifica i file e approva il contenuto: fino ad allora non si avvia.",
  "vulnerabilita.op.azione.spiega.blocked": {
    one: "Su {count} servizio il file è cambiato: lì l'azione è ferma finché non approvi il nuovo contenuto.",
    other: "Su {count} servizi il file è cambiato: lì l'azione è ferma finché non approvi il nuovo contenuto.",
  },
  "vulnerabilita.op.azione.spiega.disabled": "Spenta: nessuno la può avviare.",
  "vulnerabilita.op.azione.tipo": "Azione",
  "vulnerabilita.op.azione.nome": "Nome",
  "vulnerabilita.op.azione.motore": "Motore",
  "vulnerabilita.op.azione.integrazione": "Integrazione",
  "vulnerabilita.op.azione.file": "File del workflow",
  "vulnerabilita.op.azione.ramo": "Ramo",
  "vulnerabilita.op.azione.credenziale": "Credenziale di avvio",
  "vulnerabilita.op.azione.credenziale_si": "Impostata {when}",
  "vulnerabilita.op.azione.credenziale_no": "Non impostata",
  "vulnerabilita.op.azione.imposta_credenziale": "Credenziale di avvio",
  "vulnerabilita.op.azione.sostituisci_credenziale": "Sostituisci la credenziale di avvio",
  "vulnerabilita.op.azione.credenziale_hint":
    "Separata da quella di lettura e con il solo permesso di avviare: Regia la conserva cifrata e non la mostra più.",
  "vulnerabilita.op.azione.togli_credenziale": "Togli la credenziale",
  "vulnerabilita.op.azione.approvati": "Contenuti approvati",
  "vulnerabilita.op.azione.nessuno_approvato": "Nessuno.",
  "vulnerabilita.op.azione.togli": "togli",
  "vulnerabilita.op.azione.da_approvare": "Visti nei repository e non approvati",
  "vulnerabilita.op.azione.senza_file": "Repository senza il file del workflow",
  "vulnerabilita.op.azione.senza_file_spiega":
    "In questi repository non c'è {file} sul ramo {ramo}, oppure l'integrazione non vede il repository: lì l'azione non si può avviare. Non è un errore. Se il servizio deve averla, aggiungi il file come negli altri repository e poi premi «Verifica i file»; se il repository non ha codice da analizzare (per esempio contiene solo un sito già pubblicato), non serve fare niente.",
  "vulnerabilita.op.azione.non_letti": "File che Regia non è riuscita a leggere",
  "vulnerabilita.op.azione.non_letti_spiega":
    "Di solito è un problema di accesso: controlla nell'integrazione che il repository sia visibile e che la credenziale sia valida, poi premi «Verifica i file».",
  "vulnerabilita.op.azione.approva": "Approva",
  "vulnerabilita.op.azione.nota": "Nota per l'approvazione (facoltativa)",
  "vulnerabilita.op.azione.modifica": "Modifica",
  "vulnerabilita.op.azione.revisione": "Revisione del file simulato",
  "vulnerabilita.op.azione.revisione_hint":
    "Cambiarla equivale a cambiare il file: l'azione si ferma finché non approvi il nuovo contenuto.",
  "vulnerabilita.op.azione.salva": "Salva",
  "vulnerabilita.op.azione.spegni": "Spegni",
  "vulnerabilita.op.azione.accendi": "Accendi",
  "vulnerabilita.op.azione.verifica": "Verifica i file",
  "vulnerabilita.op.azione.verifica_hint":
    "Legge il file in ogni repository e ne mostra il contenuto (lo SHA) da approvare.",

  // Configurazione: limiti.
  "vulnerabilita.op.limiti.titolo": "Limiti",
  "vulnerabilita.op.limiti.servizio": "Richieste all'ora per servizio",
  "vulnerabilita.op.limiti.servizio_hint": "Oltre, la richiesta è respinta con il motivo.",
  "vulnerabilita.op.limiti.organizzazione": "Richieste all'ora per l'organizzazione",
  "vulnerabilita.op.limiti.organizzazione_hint": "Tutte le azioni, su tutti i servizi.",
  "vulnerabilita.op.limiti.finestra": "Minuti in cui una riuscita vale ancora",
  "vulnerabilita.op.limiti.finestra_hint": "Chi chiede la stessa azione entro questo tempo ritrova quella riuscita.",
  "vulnerabilita.op.limiti.salva": "Salva i limiti",
  "vulnerabilita.op.limiti.salvati": "Limiti salvati.",
} satisfies Source;
