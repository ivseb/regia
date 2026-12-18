// Organizzazioni (tenant) dall'interfaccia, per il superamministratore (area «organizzazioni»).
// Le chiavi iniziano con «organizations.»: vedi docs/sviluppo/testi-e-lingue.md.
import type { Source } from "../types";

export default {
  "organizations.path": "piattaforma / organizzazioni",
  "organizations.title": "Organizzazioni",
  "organizations.gestisci": "Gestisci organizzazioni",
  "organizations.riservato": "Questa pagina è riservata al superamministratore dell'istanza.",
  "organizations.intro":
    "Un'organizzazione è uno spazio separato, con le sue persone, i suoi dati e le sue impostazioni: niente di quello che c'è in una si vede nelle altre. Creandola ne diventi amministratore con il tuo account.",
  "organizations.entra": "Entra",

  "organizations.nuova.title": "Nuova organizzazione",
  "organizations.nuova.nome": "Nome",
  "organizations.nuova.slug": "Identificativo",
  "organizations.nuova.slugHelp": "Minuscole, cifre e trattini (da 2 a 63 caratteri). Non si cambia più.",
  "organizations.nuova.lingua": "Lingua",
  "organizations.nuova.linguaHelp": "È la lingua dei nomi di tipi, fasi, ruoli e processi di partenza.",
  "organizations.nuova.valuta": "Valuta base",
  "organizations.nuova.altroAdmin": "Un altro amministratore (facoltativo)",
  "organizations.nuova.altroAdminHelp": "Se la scrivi, la persona riceve un invito con il ruolo di amministratore.",
  "organizations.nuova.crea": "Crea organizzazione",
  "organizations.nuova.creando": "Creazione in corso…",

  "organizations.fatto.title": "«{name}» è pronta",
  "organizations.fatto.testo":
    "Sei già amministratore: entra per iniziare. Ti portiamo su «Inizia da qui», dove si sceglie anche un modello di partenza per il tipo di azienda.",
  "organizations.fatto.altra": "Crea un'altra organizzazione",

  "organizations.persone.title": "Come metterci dentro le persone",
  "organizations.persone.passo1": "Entra nell'organizzazione con «Entra».",
  "organizations.persone.passo2": "Apri Configurazione → Persone e accessi.",
  "organizations.persone.passo3":
    "Premi «Aggiungi persona», scegli «Invita», scrivi l'email e il ruolo: la persona riceve un link per accedere.",
  "organizations.persone.nota":
    "Chi ha già un account su questa istanza lo riusa: con la stessa email entra anche nella nuova organizzazione e le cambia dal menu in alto.",
  "organizations.persone.vai": "Entra e apri Persone e accessi",

  "organizations.invito.inviato": "Invito inviato per email a {email}.",
  "organizations.invito.copia": "Invito pronto per {email}: l'istanza non invia email, copia il link e consegnalo tu.",
  "organizations.invito.link": "Link di invito",
  "organizations.invito.errore":
    "L'organizzazione è stata creata, ma l'invito all'altro amministratore non è riuscito: puoi rifarlo da Persone e accessi.",

  "organizations.elenco.title": "Organizzazioni dell'istanza",
  "organizations.elenco.persone": { one: "{count} persona", other: "{count} persone" },
  "organizations.elenco.attiva": "Sei qui",
  "organizations.elenco.nonMembro": "Non ne fai parte",
  "organizations.entraDUfficio": "Entra d'ufficio",
  "organizations.dUfficio.effetto":
    "Entrando diventi membro con il ruolo di amministratore: lo trovi in Persone e accessi e nel registro dell'organizzazione.",
  "organizations.altre": "Altre (entri d'ufficio)",

  "organizations.stato.attiva": "Attiva",
  "organizations.stato.sospesa": "Sospesa",
  "organizations.stato.etichetta": "Stato",
  "organizations.rinomina": "Rinomina",
  "organizations.rinomina.nome": "Nome dell'organizzazione {name}",
  "organizations.rinomina.salva": "Salva",
  "organizations.rinomina.annulla": "Annulla",
  "organizations.sospendi": "Sospendi",
  "organizations.sospendi.sicuro": "Sì, sospendi",
  "organizations.sospendi.effetto":
    "I membri non potranno più entrare finché non la riattivi. I dati restano: non viene cancellato niente.",
  "organizations.sospendi.stessa": "Non puoi sospendere l'organizzazione in cui stai lavorando: entra in un'altra.",
  "organizations.riattiva": "Riattiva",
  "organizations.altrove": "{key} sta nell'altra tua organizzazione «{name}», non in questa.",
  "organizations.vaiA": "Vai a «{name}»",
  "organizations.conDaFare": {
    zero: "{name} · niente da fare",
    one: "{name} · {count} da fare",
    other: "{name} · {count} da fare",
  },
  "organizations.sospesaTra": "{name} (sospesa)",

  "organizations.sospesa.title": "Organizzazione sospesa",
  "organizations.sospesa.testo": {
    one: "L'organizzazione «{name}» è sospesa. Rivolgiti all'amministratore dell'istanza.",
    other: "Le organizzazioni {name} sono sospese. Rivolgiti all'amministratore dell'istanza.",
  },
} satisfies Source;
