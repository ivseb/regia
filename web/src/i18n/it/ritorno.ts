// Ritorno alla richiesta («non fattibile così») e chiusura con restituzione del budget non impegnato:
// scheda del progetto (RitornoRichiesta.tsx, RestituzioneBudget.tsx), portale (PortalRitornoDecisione.tsx) e
// impostazione del demand (RitornoImpostazione.tsx).
import type { Source } from "../types";

export default {
  "ritorno.title": "Richiesta e budget",
  "ritorno.reason": "Motivo",
  "ritorno.days": { one: "{count} giorno", other: "{count} giorni" },
  "ritorno.notConfigured":
    "Il ritorno alla richiesta non è ancora configurato: chi amministra sceglie, nelle impostazioni del portale, la fase in cui la richiesta torna al business.",
  "ritorno.noOpenRequest": "Il progetto non ha una richiesta aperta a cui tornare.",
  "ritorno.proposal.project": "La valutazione del progetto ha chiuso con esito «{outcome}»: così non si può fare?",
  "ritorno.proposal.wp": "La valutazione di un work package ha chiuso con esito «{outcome}»: così non si può fare?",
  "ritorno.proposal.negative": "non favorevole",
  "ritorno.action.fromReview": "Riporta alla richiesta",
  "ritorno.action.open": "Riporta alla richiesta",
  "ritorno.action.others": "Altre azioni",
  "ritorno.action.close": "Chiudi e restituisci il budget non impegnato",
  "ritorno.action.hint":
    "«Riporta alla richiesta» dice al business che così non si può: la richiesta passa a «{phase}» e il progetto resta dov'è, in attesa della sua decisione.",
  "ritorno.waiting.title": "In attesa della decisione del business",
  "ritorno.waiting.text":
    "La richiesta {request} è tornata al business il {day} per mano di {who}. Il progetto resta com'è finché il business non decide.",
  "ritorno.waiting.adminHint":
    "La chiusura la decide il business dal portale. Chi amministra può chiudere d'ufficio, con la motivazione.",
  "ritorno.returned": "Budget non impegnato restituito: {amount} il {day}",
  "ritorno.status.open": "{request}: in attesa della decisione del business",
  "ritorno.status.proceed": "{request}: il business ha deciso di proseguire",
  "ritorno.status.variation": "{request}: il business ha chiesto una variazione",
  "ritorno.status.closed": "{request}: il business ha chiuso",
  "ritorno.history.reason": "Motivo: {reason}",
  "ritorno.history.note": "{who}: {note}",
  "ritorno.form.title": "Riporta alla richiesta",
  "ritorno.form.intro":
    "Racconta al business perché così non si può e che strade vedi. La richiesta passa a «{phase}» e il business decide dal portale.",
  "ritorno.form.request": "Richiesta",
  "ritorno.form.review": "Valutazione da cui nasce",
  "ritorno.form.noReview": "Nessuna in particolare",
  "ritorno.form.reason": "Perché così non si può",
  "ritorno.form.constraints": "Vincoli (facoltativo)",
  "ritorno.form.alternatives": "Alternative",
  "ritorno.form.alternativesHint": "Una per riga. Costo e tempo sono facoltativi.",
  "ritorno.form.altText": "Alternativa {n}",
  "ritorno.form.altPlaceholder": "Per esempio: consegna in due rilasci",
  "ritorno.form.cost": "Costo (€)",
  "ritorno.form.time": "Giorni",
  "ritorno.form.removeAlt": "Togli l'alternativa {n}",
  "ritorno.form.addAlt": "Aggiungi un'alternativa",
  "ritorno.form.submit": "Riporta alla richiesta",
  "ritorno.form.cancel": "Annulla",
  "ritorno.close.title": "Chiudi e restituisci il budget non impegnato",
  "ritorno.close.intro":
    "Il progetto si annulla, la richiesta si chiude e ciò che non è ancora impegnato torna a chi l'aveva stanziato. Prima di confermare vedi quanto e a chi.",
  "ritorno.close.waiting": "La richiesta aspetta la decisione del business: la chiusura la decide lui dal portale.",
  "ritorno.close.waitingAdmin":
    "La richiesta aspetta la decisione del business. Chiudendo d'ufficio scavalchi la sua decisione: resta nella storia, con la tua motivazione.",
  "ritorno.close.total": "Tornano {amount}",
  "ritorno.close.target": "{amount} a {target} ({period})",
  "ritorno.close.col.node": "Stanziamento",
  "ritorno.close.col.allocated": "Stanziato",
  "ritorno.close.col.used": "Già impegnato",
  "ritorno.close.col.returns": "Torna",
  "ritorno.close.committedNote": "«Già impegnato» è ciò che è stato ordinato o speso (il maggiore dei due): non torna.",
  "ritorno.close.nothing": "Non c'è niente da restituire: tutto lo stanziato è già impegnato.",
  "ritorno.close.unlink": {
    one: "{count} budget si scollega dallo stanziamento.",
    other: "{count} budget si scollegano dagli stanziamenti.",
  },
  "ritorno.close.requests": "Si chiude anche la richiesta: {keys}.",
  "ritorno.close.reason": "Perché si chiude",
  "ritorno.close.confirm": "Chiudi e restituisci",
  "ritorno.portal.title": "Così non si può fare: tocca a te decidere",
  "ritorno.portal.intro":
    "Chi lavora al progetto «{project}» ha detto che la richiesta non si può realizzare com'era pensata. Leggi il motivo e scegli come andare avanti.",
  "ritorno.portal.outcome": "Esito",
  "ritorno.portal.notFeasible": "Non fattibile così",
  "ritorno.portal.review": "Valutazione",
  "ritorno.portal.constraints": "Vincoli",
  "ritorno.portal.readOnly": "La decisione spetta a chi ha aperto la richiesta o allo sponsor.",
  "ritorno.portal.decided.proceed": "Hai deciso di proseguire con un'alternativa ({who}, {day}).",
  "ritorno.portal.decided.variation":
    "È stata chiesta una variazione ({who}, {day}): la richiesta è tornata in approvazione.",
  "ritorno.portal.decided.closed": "La richiesta è stata chiusa ({who}, {day}).",
  "ritorno.portal.choose": "Come vuoi andare avanti?",
  "ritorno.portal.choice.proceed": "Prosegui con un'alternativa",
  "ritorno.portal.choice.variation": "Chiedi una variazione",
  "ritorno.portal.choice.close": "Chiudi la richiesta",
  "ritorno.portal.choiceHint.proceed":
    "La richiesta torna dov'era e il progetto continua. Se cambiano perimetro, tempi o costo, chi guida il progetto apre la change request.",
  "ritorno.portal.choiceHint.variation":
    "Serve più budget o più tempo: la richiesta torna in approvazione con la variazione.",
  "ritorno.portal.choiceHint.close":
    "Il progetto si annulla, la richiesta si chiude e il budget non ancora impegnato torna a chi l'aveva stanziato.",
  "ritorno.portal.alternatives": "Con quale alternativa?",
  "ritorno.portal.extraBudget": "Budget in più (€)",
  "ritorno.portal.extraDays": "Giorni in più",
  "ritorno.portal.note": "Una nota (facoltativa)",
  "ritorno.portal.noteRequired": "Perché lo decidi (obbligatorio)",
  "ritorno.portal.byAdmin":
    "Decidi d'ufficio al posto del business: la decisione resta nella storia con la tua motivazione.",
  "ritorno.portal.submit": "Conferma la decisione",
  "ritorno.settings.title": "Quando il progetto dice «così non si può»",
  "ritorno.settings.intro":
    "Fase del processo della richiesta in cui la richiesta torna al business, che decide dal portale se proseguire, chiedere una variazione o chiudere.",
  "ritorno.settings.phase": "Fase di ritorno",
  "ritorno.settings.default": "Quella di partenza («Da ridecidere», se il processo ce l'ha)",
  "ritorno.settings.effective": "Oggi la richiesta torna in «{phase}».",
  "ritorno.settings.notConfigured":
    "Non configurato: nel processo di questa organizzazione non c'è «Da ridecidere». Scegli una fase.",
  "ritorno.settings.transitions":
    "Il processo deve prevedere, come passaggi di sistema, l'andata dalla fase in cui si trova la richiesta e il ritorno verso quelle da cui riparte.",
  "ritorno.settings.save": "Salva",
} satisfies Source;
