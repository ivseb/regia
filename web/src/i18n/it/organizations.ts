// Organizzazioni (tenant) dall'interfaccia, per il superamministratore (area «organizzazioni»).
// Le chiavi iniziano con «organizations.»: vedi docs/development/texts-and-languages.md.
import type { Source } from "../types";

export default {
  "organizations.path": "piattaforma / organizzazioni",
  "organizations.title": "Organizzazioni",
  "organizations.manage": "Gestisci organizzazioni",
  "organizations.confidential": "Questa pagina è riservata al superamministratore dell'istanza.",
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
  "organizations.nuova.otherAdmin": "Un altro amministratore (facoltativo)",
  "organizations.nuova.otherAdminHelp": "Se la scrivi, la persona riceve un invito con il ruolo di amministratore.",
  "organizations.nuova.crea": "Crea organizzazione",
  "organizations.nuova.creating": "Creazione in corso…",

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

  "organizations.invitation.inviato": "Invito inviato per email a {email}.",
  "organizations.invitation.copy":
    "Invito pronto per {email}: l'istanza non invia email, copia il link e consegnalo tu.",
  "organizations.invitation.link": "Link di invito",
  "organizations.invitation.errore":
    "L'organizzazione è stata creata, ma l'invito all'altro amministratore non è riuscito: puoi rifarlo da Persone e accessi.",

  "organizations.elenco.title": "Organizzazioni dell'istanza",
  "organizations.elenco.persone": { one: "{count} persona", other: "{count} persone" },
  "organizations.elenco.attiva": "Sei qui",
  "organizations.elenco.nonMember": "Non ne fai parte",
  "organizations.enterExOfficio": "Entra d'ufficio",
  "organizations.automatically.effect":
    "Entrando diventi membro con il ruolo di amministratore: lo trovi in Persone e accessi e nel registro dell'organizzazione.",
  "organizations.altre": "Altre (entri d'ufficio)",

  "organizations.stato.attiva": "Attiva",
  "organizations.stato.sospesa": "Sospesa",
  "organizations.stato.etichetta": "Stato",
  "organizations.rename": "Rinomina",
  "organizations.rename.nome": "Nome dell'organizzazione {name}",
  "organizations.rename.salva": "Salva",
  "organizations.rename.annulla": "Annulla",
  "organizations.suspend": "Sospendi",
  "organizations.suspend.safe": "Sì, sospendi",
  "organizations.suspend.effect":
    "I membri non potranno più entrare finché non la riattivi. I dati restano: non viene cancellato niente. Per eliminarla del tutto, prima va sospesa.",
  "organizations.suspend.same": "Non puoi sospendere l'organizzazione in cui stai lavorando: entra in un'altra.",
  "organizations.reactivate": "Riattiva",
  "organizations.delete": "Elimina",
  "organizations.delete.title": "Eliminare «{name}» per sempre?",
  "organizations.delete.what": {
    one: "Si cancella tutto quello che contiene: richieste, progetti, documenti, impostazioni, registro e i ruoli di {count} persona. Non si torna indietro.",
    other:
      "Si cancella tutto quello che contiene: richieste, progetti, documenti, impostazioni, registro e i ruoli di {count} persone. Non si torna indietro.",
  },
  "organizations.delete.stays":
    "Restano gli account delle persone: chi lavora anche in altre organizzazioni continua come prima. L'identificativo torna libero.",
  "organizations.delete.confirm": "Per confermare scrivi l'identificativo: {slug}",
  "organizations.delete.do": "Elimina per sempre",
  "organizations.delete.doing": "Eliminazione in corso…",
  "organizations.delete.cancel": "Annulla",
  "organizations.deleted.title": "Organizzazioni eliminate",
  "organizations.deleted.by": "Eliminata il {date} da {name}",
  "organizations.deleted.on": "Eliminata il {date}",
  "organizations.altrove": "{key} sta nell'altra tua organizzazione «{name}», non in questa.",
  "organizations.vaiA": "Vai a «{name}»",
  "organizations.conDaFare": {
    zero: "{name} · niente da fare",
    one: "{name} · {count} da fare",
    other: "{name} · {count} da fare",
  },
  "organizations.suspendedBetween": "{name} (sospesa)",

  "organizations.sospesa.title": "Organizzazione sospesa",
  "organizations.sospesa.testo": {
    one: "L'organizzazione «{name}» è sospesa. Rivolgiti all'amministratore dell'istanza.",
    other: "Le organizzazioni {name} sono sospese. Rivolgiti all'amministratore dell'istanza.",
  },
} satisfies Source;
