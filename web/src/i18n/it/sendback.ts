// Ritorno alla richiesta («non fattibile così») e chiusura con restituzione del budget non impegnato:
// scheda del progetto (RequestSendback.tsx, BudgetRefund.tsx), portale (PortalSendbackDecision.tsx) e
// impostazione del demand (SendbackSettings.tsx).
import type { Source } from "../types";

export default {
  "sendback.title": "Richiesta e budget",
  "sendback.reason": "Motivo",
  "sendback.days": { one: "{count} giorno", other: "{count} giorni" },
  "sendback.notConfigured":
    "Il ritorno alla richiesta non è ancora configurato: chi amministra sceglie, nelle impostazioni del portale, la fase in cui la richiesta torna al business.",
  "sendback.noOpenRequest": "Il progetto non ha una richiesta aperta a cui tornare.",
  "sendback.proposal.project": "La valutazione del progetto ha chiuso con esito «{outcome}»: così non si può fare?",
  "sendback.proposal.wp": "La valutazione di un work package ha chiuso con esito «{outcome}»: così non si può fare?",
  "sendback.proposal.negative": "non favorevole",
  "sendback.action.fromReview": "Riporta alla richiesta",
  "sendback.action.open": "Riporta alla richiesta",
  "sendback.action.others": "Altre azioni",
  "sendback.action.close": "Chiudi e restituisci il budget non impegnato",
  "sendback.action.hint":
    "«Riporta alla richiesta» dice al business che così non si può: la richiesta passa a «{phase}» e il progetto resta dov'è, in attesa della sua decisione.",
  "sendback.waiting.title": "In attesa della decisione del business",
  "sendback.waiting.text":
    "La richiesta {request} è tornata al business il {day} per mano di {who}. Il progetto resta com'è finché il business non decide.",
  "sendback.waiting.adminHint":
    "La chiusura la decide il business dal portale. Chi amministra può chiudere d'ufficio, con la motivazione.",
  "sendback.returned": "Budget non impegnato restituito: {amount} il {day}",
  "sendback.status.open": "{request}: in attesa della decisione del business",
  "sendback.status.proceed": "{request}: il business ha deciso di proseguire",
  "sendback.status.variation": "{request}: il business ha chiesto una variazione",
  "sendback.status.closed": "{request}: il business ha chiuso",
  "sendback.history.reason": "Motivo: {reason}",
  "sendback.history.note": "{who}: {note}",
  "sendback.form.title": "Riporta alla richiesta",
  "sendback.form.intro":
    "Racconta al business perché così non si può e che strade vedi. La richiesta passa a «{phase}» e il business decide dal portale.",
  "sendback.form.request": "Richiesta",
  "sendback.form.review": "Valutazione da cui nasce",
  "sendback.form.noReview": "Nessuna in particolare",
  "sendback.form.reason": "Perché così non si può",
  "sendback.form.constraints": "Vincoli (facoltativo)",
  "sendback.form.alternatives": "Alternative",
  "sendback.form.alternativesHint": "Una per riga. Costo e tempo sono facoltativi.",
  "sendback.form.altText": "Alternativa {n}",
  "sendback.form.altPlaceholder": "Per esempio: consegna in due rilasci",
  "sendback.form.cost": "Costo (€)",
  "sendback.form.time": "Giorni",
  "sendback.form.removeAlt": "Togli l'alternativa {n}",
  "sendback.form.addAlt": "Aggiungi un'alternativa",
  "sendback.form.submit": "Riporta alla richiesta",
  "sendback.form.cancel": "Annulla",
  "sendback.close.title": "Chiudi e restituisci il budget non impegnato",
  "sendback.close.intro":
    "Il progetto si annulla e ciò che non è ancora impegnato torna a chi l'aveva stanziato. Se la richiesta non ha altri progetti in corso si chiude anche lei. Prima di confermare vedi quanto e a chi.",
  "sendback.close.waiting": "La richiesta aspetta la decisione del business: la chiusura la decide lui dal portale.",
  "sendback.close.waitingAdmin":
    "La richiesta aspetta la decisione del business. Chiudendo d'ufficio scavalchi la sua decisione: resta nella storia, con la tua motivazione.",
  "sendback.close.total": "Tornano {amount}",
  "sendback.close.target": "{amount} a {target} ({period})",
  "sendback.close.col.node": "Stanziamento",
  "sendback.close.col.allocated": "Stanziato",
  "sendback.close.col.used": "Già impegnato",
  "sendback.close.col.returns": "Torna",
  "sendback.close.committedNote":
    "«Già impegnato» è ciò che è stato ordinato o speso (il maggiore dei due): non torna.",
  "sendback.close.nothing": "Non c'è budget da restituire: non è stato stanziato niente, o è già tutto impegnato.",
  "sendback.close.unlink": {
    one: "{count} budget si scollega dallo stanziamento.",
    other: "{count} budget si scollegano dagli stanziamenti.",
  },
  "sendback.close.requests": "Si chiude anche la richiesta: {keys}.",
  "sendback.close.requestsStay": "La richiesta resta aperta, perché ha altri progetti in corso: {keys}.",
  "sendback.close.reason": "Perché si chiude",
  "sendback.close.confirm": "Chiudi e restituisci",
  "sendback.portal.title": "Così non si può fare: tocca a te decidere",
  "sendback.portal.intro":
    "Chi lavora al progetto «{project}» ha detto che la richiesta non si può realizzare com'era pensata. Leggi il motivo e scegli come andare avanti.",
  "sendback.portal.outcome": "Esito",
  "sendback.portal.notFeasible": "Non fattibile così",
  "sendback.portal.review": "Valutazione",
  "sendback.portal.constraints": "Vincoli",
  "sendback.portal.readOnly": "La decisione spetta a chi ha aperto la richiesta o allo sponsor.",
  "sendback.portal.decided.proceed": "Hai deciso di proseguire con un'alternativa ({who}, {day}).",
  "sendback.portal.decided.variation":
    "È stata chiesta una variazione ({who}, {day}): la richiesta è tornata in approvazione.",
  "sendback.portal.decided.closed": "Il business ha scelto di chiudere ({who}, {day}).",
  "sendback.portal.choose": "Come vuoi andare avanti?",
  "sendback.portal.choice.proceed": "Prosegui con un'alternativa",
  "sendback.portal.choice.variation": "Chiedi una variazione",
  "sendback.portal.choice.close": "Chiudi la richiesta",
  "sendback.portal.choiceHint.proceed":
    "La richiesta torna dov'era e il progetto continua. Se cambiano perimetro, tempi o costo, chi guida il progetto apre la change request.",
  "sendback.portal.choiceHint.variation":
    "Serve più budget o più tempo: la richiesta torna in approvazione con la variazione.",
  "sendback.portal.choiceHint.close":
    "Il progetto si annulla e il budget non ancora impegnato torna a chi l'aveva stanziato. La richiesta si chiude, a meno che abbia altri progetti in corso.",
  "sendback.portal.alternatives": "Con quale alternativa?",
  "sendback.portal.extraBudget": "Budget in più (€)",
  "sendback.portal.extraDays": "Giorni in più",
  "sendback.portal.note": "Una nota (facoltativa)",
  "sendback.portal.noteRequired": "Perché lo decidi (obbligatorio)",
  "sendback.portal.byAdmin":
    "Decidi d'ufficio al posto del business: la decisione resta nella storia con la tua motivazione.",
  "sendback.portal.submit": "Conferma la decisione",
  "sendback.settings.title": "Quando il progetto dice «così non si può»",
  "sendback.settings.intro":
    "Fase del processo della richiesta in cui la richiesta torna al business, che decide dal portale se proseguire, chiedere una variazione o chiudere.",
  "sendback.settings.phase": "Fase di ritorno",
  "sendback.settings.default": "Quella di partenza («Da ridecidere», se il processo ce l'ha)",
  "sendback.settings.effective": "Oggi la richiesta torna in «{phase}».",
  "sendback.settings.notConfigured":
    "Non configurato: nel processo di questa organizzazione non c'è «Da ridecidere». Scegli una fase.",
  "sendback.settings.transitions":
    "Il processo deve prevedere, come passaggi di sistema, l'andata dalla fase in cui si trova la richiesta e il ritorno verso quelle da cui riparte.",
  "sendback.settings.save": "Salva",
} satisfies Source;
