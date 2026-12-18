// Applicazione modificabile dalla scheda, dati come scelta guidata, fornitori ICT dell'applicazione,
// fascia della possibile violazione di dati personali sull'incidente (verifica di usabilità, seconda
// ondata 2A: B2, G32, G33, F19, F22). ApplicationFacts.tsx, DatiApplicazione.tsx, RiskDetail.tsx.
import type { Source } from "../types";

export default {
  // Blocco «Applicazione» e modulo di modifica (B2)
  "applicazione.edit": "Modifica",
  "applicazione.editTitle": "Modifica l'applicazione",
  "applicazione.rto": "RTO",
  "applicazione.rpo": "RPO",
  "applicazione.rtoHint": "Entro quanto l'applicazione deve tornare disponibile dopo un'interruzione.",
  "applicazione.rpoHint": "Quanti dati si possono perdere al massimo, misurati in tempo.",
  "applicazione.durationEmpty": "Lascia vuoto se non è ancora deciso: il valore si toglie.",
  "applicazione.unit.min": "minuti",
  "applicazione.unit.h": "ore",
  "applicazione.unit.d": "giorni",
  "applicazione.codeHint":
    "Il codice riconosce l'applicazione negli import CSV. Se è sbagliato correggilo qui: un import con il nome uguale aggiorna questa applicazione, senza doppioni.",
  "applicazione.origin": "Origine",
  "applicazione.origin.internal": "Sviluppata da noi",
  "applicazione.origin.third_party": "Di terze parti",
  "applicazione.originHint":
    "Il software di terze parti (Gitea, Traefik...) lo gestiamo ma non lo scriviamo: le viste lo segnano con «Di terze parti» e si può isolare o nascondere.",
  "applicazione.hosting": "Hosting",
  "applicazione.hostingHint": "Dove gira: per esempio on-premise, cloud UE, cloud extra UE, SaaS.",
  "applicazione.critical": "Supporta una funzione critica o importante (DORA)",
  "applicazione.continuityOnly":
    "Puoi cambiare RTO, RPO e funzione critica. Codice, team, criticità, dati e hosting li cambia chi gestisce l'architettura.",
  "applicazione.save": "Salva",
  "applicazione.cancel": "Annulla",
  "applicazione.saved": "Modifiche salvate.",
  "applicazione.rtoRpo": "RTO / RPO",
  "applicazione.dataToReview": "«{value}»: da rivedere, scegli i tipi di dati",
  "applicazione.dataNone": "Non indicati",
  "applicazione.badDuration": "Scrivi un numero (anche con la virgola), oppure lascia vuoto.",

  // Dati come scelta guidata (G32)
  "applicazione.data.legend": "Dati trattati",
  "applicazione.data.hint":
    "Scegli tutti i tipi che l'applicazione conserva o elabora. La privacy li usa per riconoscere le violazioni di dati personali: anche i dati finanziari e le credenziali contano come personali, se non sono solo dell'azienda.",
  "applicazione.data.personali": "Personali",
  "applicazione.data.personali.hint": "nomi, contatti, anagrafiche, identificativi",
  "applicazione.data.particolari": "Particolari",
  "applicazione.data.particolari.hint": "salute, biometrici, genetici, opinioni (art. 9 GDPR)",
  "applicazione.data.giudiziari": "Giudiziari",
  "applicazione.data.giudiziari.hint": "condanne e reati (art. 10 GDPR)",
  "applicazione.data.finanziari": "Finanziari",
  "applicazione.data.finanziari.hint": "conti, carte, pagamenti",
  "applicazione.data.credenziali": "Credenziali",
  "applicazione.data.credenziali.hint": "password, chiavi, token di accesso",
  "applicazione.data.aziendali": "Solo aziendali",
  "applicazione.data.aziendali.box": "Solo dati aziendali, non di persone",
  "applicazione.data.aziendali.hint":
    "conti dell'azienda, chiavi di servizio: la privacy non li conta come dati personali",
  "applicazione.data.nessuno": "Nessuno di questi",
  "applicazione.data.nessuno.hint": "solo dati pubblici, aggregati o tecnici",

  // Fornitori ICT dell'applicazione (F19)
  "applicazione.providers.title": "Fornitori ICT",
  "applicazione.providers.empty": "Nessun fornitore ICT collegato.",
  "applicazione.providers.pick": "Scegli un fornitore",
  "applicazione.providers.link": "Collega",
  "applicazione.providers.readOnly": "I fornitori li collega chi gestisce i rischi ICT.",
  "applicazione.providers.new": "Il fornitore non c'è? Crealo nel registro dei fornitori",

  // Elenco delle applicazioni (F22)
  "applicazione.col.code": "Codice",
  "applicazione.col.team": "Team owner",
  "applicazione.col.criticality": "Criticità",

  // Possibile violazione di dati personali sull'incidente (G33)
  "applicazione.breach.title": "Possibile violazione di dati personali",
  "applicazione.breach.deadline": "Notifica al Garante entro il {when}",
  "applicazione.breach.notified": "Notifica al Garante inviata il {when}.",
  "applicazione.breach.notifiedLate": "Notifica al Garante inviata in ritardo, il {when}.",
  "applicazione.breach.notRequired": "Il DPO ha stabilito che la notifica al Garante non è dovuta.",
  "applicazione.breach.why.application": "Colpisce applicazioni con dati personali: {apps}.",
  "applicazione.breach.why.treatment": "Il DPO l'ha collegata a un trattamento di dati personali.",
  "applicazione.breach.why.manual": "Il DPO l'ha segnata come violazione di dati personali.",
  "applicazione.breach.alerted": "Avviso al DPO partito il {when} ({dpos}): decide se e come notificare.",
  "applicazione.breach.toAlert": "Avvisa il DPO ({dpos}): decide se e come notificare.",
  "applicazione.breach.noDpo":
    "Nessuno in Regia ha il ruolo di DPO: avvisa tu chi si occupa della protezione dei dati.",
  "applicazione.breach.open": "Apri la vista DPO",
} satisfies Source;
