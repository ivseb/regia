import type { Source } from "../types";

export default {
  // Reparto dell'IdP, coda «da collocare», regole gruppo IdP → ruolo (Identità aziendale).
  "identity.department.claim": "Campo del reparto",
  "identity.department.claimHelp":
    "Il campo in cui l'accesso aziendale manda il reparto della persona, per collocarla nella sua unità principale. Vuoto: il reparto non si legge al login. Con SCIM arriva dall'estensione enterprise (department, altrimenti costCenter).",
  "identity.queue.title": "Persone da collocare",
  "identity.queue.intro":
    "L'IdP manda un reparto che non corrisponde a nessuna unità, per codice, alias o nome. Finché non lo colleghi a un'unità queste persone non ricevono incarichi da regola.",
  "identity.queue.people": {
    one: "{count} persona: {names}",
    other: "{count} persone: {names}",
  },
  "identity.queue.unit": "Unità",
  "identity.queue.choose": "Scegli un'unità",
  "identity.queue.locate": "Colloca",
  "identity.rules.title": "Regole per gli incarichi",
  "identity.rules.intro":
    "Chi sta in un gruppo dell'IdP riceve un ruolo da solo. Con «sulla propria unità principale» una regola vale per tutti i reparti: l'unità si legge dalla persona. Se l'IdP toglie la persona dal gruppo, cade l'incarico di quella regola e solo quello.",
  "identity.rules.sentence": "Chi è nel gruppo «{group}» riceve «{role}» {scope}",
  "identity.rules.scope.primary_unit": "sulla propria unità principale",
  "identity.rules.scope.org": "sull'intera organizzazione",
  "identity.rules.group": "Gruppo dell'IdP",
  "identity.rules.role": "Ruolo",
  "identity.rules.scope": "Dove vale",
  "identity.rules.choose": "Scegli",
  "identity.rules.preview": "Vedi chi lo riceve",
  "identity.rules.previewPeople": {
    one: "{count} persona riceverà il ruolo",
    other: "{count} persone riceveranno il ruolo",
  },
  "identity.rules.previewUnits": {
    one: "su {count} unità",
    other: "su {count} unità diverse",
  },
  "identity.rules.previewNames": "Per esempio: {names}.",
  "identity.rules.previewWithout": {
    one: "{count} persona non ha un'unità principale e non lo riceve: {names}.",
    other: "{count} persone non hanno un'unità principale e non lo ricevono: {names}.",
  },
  "identity.rules.previewExternals": {
    one: "{count} persona esterna non riceve mai ruoli sull'organizzazione.",
    other: "{count} persone esterne non ricevono mai ruoli sull'organizzazione.",
  },
  "identity.rules.confirmOrg": "Confermo: il ruolo vale su tutta l'organizzazione",
  "identity.rules.save": "Salva la regola",
  "identity.rules.delete": "Togli la regola",
  "identity.rules.deleteHelp": "Gli incarichi che dava cadono; quelli dati a mano restano.",
  "identity.origin.idpRule": "da una regola dell'IdP",
  "identity.assignment.confirmBy": "da confermare entro il {date}",
  "identity.assignment.confirm": "Conferma",
  "identity.assignment.confirmHelp": "La persona ha cambiato unità: senza conferma l'incarico decade.",
  "identity.notif.confirm": {
    one: "{member} ha cambiato unità, da «{from}» a «{to}»: un incarico aspetta la tua conferma entro il {date}",
    other:
      "{member} ha cambiato unità, da «{from}» a «{to}»: {count} incarichi aspettano la tua conferma entro il {date}",
  },
  "identity.notif.lapsed":
    "L'incarico «{role}» di {member} su «{unit}» è decaduto: nessuno l'ha confermato dopo lo spostamento",
} satisfies Source;
