// Applicazione modificabile dalla scheda, dati come scelta guidata, fornitori ICT dell'applicazione,
// fascia della possibile violazione di dati personali sull'incidente. ApplicationFacts.tsx, ApplicationData.tsx, RiskDetail.tsx.
import type { Source } from "../types";

export default {
  // Blocco «Applicazione» e modulo di modifica
  "application.edit": "Modifica",
  "application.editTitle": "Modifica l'applicazione",
  "application.rto": "Ripartire entro (RTO)",
  "application.rpo": "Dati che si possono perdere (RPO)",
  "application.rtoHint": "Entro quanto l'applicazione deve tornare disponibile dopo un'interruzione.",
  "application.rpoHint": "Quanti dati si possono perdere al massimo, misurati in tempo.",
  "application.durationEmpty": "Lascia vuoto se non è ancora deciso: il valore si toglie.",
  "application.unit.min": "minuti",
  "application.unit.h": "ore",
  "application.unit.d": "giorni",
  "application.codeHint":
    "Il codice riconosce l'applicazione negli import CSV. Se è sbagliato correggilo qui: un import con il nome uguale aggiorna questa applicazione, senza doppioni.",
  "application.origin": "Origine",
  "application.origin.internal": "Sviluppata da noi",
  "application.origin.third_party": "Di terze parti",
  "application.originHint":
    "Il software di terze parti (Gitea, Traefik...) lo gestiamo ma non lo scriviamo: le viste lo segnano con «Di terze parti» e si può isolare o nascondere.",
  "application.hosting": "Hosting",
  "application.hostingHint": "Dove gira: per esempio on-premise, cloud UE, cloud extra UE, SaaS.",
  "application.critical": "Supporta una funzione critica o importante (DORA)",
  "application.continuityOnly":
    "Puoi cambiare RTO, RPO e funzione critica. Codice, team, criticità, dati e hosting li cambia chi gestisce l'architettura.",
  "application.save": "Salva",
  "application.cancel": "Annulla",
  "application.saved": "Modifiche salvate.",
  "application.rtoRpo": "RTO / RPO",
  "application.dataToReview": "«{value}»: da rivedere, scegli i tipi di dati",
  "application.dataNone": "Non indicati",
  "application.badDuration": "Scrivi un numero (anche con la virgola), oppure lascia vuoto.",

  // Dati come scelta guidata
  "application.data.legend": "Dati trattati",
  "application.data.hint":
    "Scegli tutti i tipi che l'applicazione conserva o elabora. La privacy li usa per riconoscere le violazioni di dati personali: anche i dati finanziari e le credenziali contano come personali, se non sono solo dell'azienda.",
  "application.data.personal": "Personali",
  "application.data.personal.hint": "nomi, contatti, anagrafiche, identificativi",
  "application.data.special": "Particolari",
  "application.data.special.hint": "salute, biometrici, genetici, opinioni (art. 9 GDPR)",
  "application.data.judicial": "Giudiziari",
  "application.data.judicial.hint": "condanne e reati (art. 10 GDPR)",
  "application.data.financial": "Finanziari",
  "application.data.financial.hint": "conti, carte, pagamenti",
  "application.data.credentials": "Credenziali",
  "application.data.credentials.hint": "password, chiavi, token di accesso",
  "application.data.company_only": "Solo aziendali",
  "application.data.company_only.box": "Solo dati aziendali, non di persone",
  "application.data.company_only.hint":
    "conti dell'azienda, chiavi di servizio: la privacy non li conta come dati personali",
  "application.data.none": "Nessuno di questi",
  "application.data.none.hint": "solo dati pubblici, aggregati o tecnici",

  // Fornitori ICT dell'applicazione
  "application.providers.title": "Fornitori ICT",
  "application.providers.empty": "Nessun fornitore ICT collegato.",
  "application.providers.pick": "Scegli un fornitore",
  "application.providers.link": "Collega",
  "application.providers.readOnly": "I fornitori li collega chi gestisce i rischi ICT.",
  "application.providers.new": "Il fornitore non c'è? Crealo nel registro dei fornitori",

  // Elenco delle applicazioni
  "application.col.code": "Codice",
  "application.col.team": "Team owner",
  "application.col.criticality": "Criticità",

  // Possibile violazione di dati personali sull'incidente
  "application.breach.title": "Possibile violazione di dati personali",
  "application.breach.deadline": "Notifica al Garante entro il {when}",
  "application.breach.notified": "Notifica al Garante inviata il {when}.",
  "application.breach.notifiedLate": "Notifica al Garante inviata in ritardo, il {when}.",
  "application.breach.notRequired": "Il DPO ha stabilito che la notifica al Garante non è dovuta.",
  "application.breach.why.application": "Colpisce applicazioni con dati personali: {apps}.",
  "application.breach.why.treatment": "Il DPO l'ha collegata a un trattamento di dati personali.",
  "application.breach.why.manual": "Il DPO l'ha segnata come violazione di dati personali.",
  "application.breach.alerted": "Avviso al DPO partito il {when} ({dpos}): decide se e come notificare.",
  "application.breach.toAlert": "Avvisa il DPO ({dpos}): decide se e come notificare.",
  "application.breach.noDpo": "Nessuno in Regia ha il ruolo di DPO: avvisa tu chi si occupa della protezione dei dati.",
  "application.breach.open": "Apri la vista DPO",
} satisfies Source;
