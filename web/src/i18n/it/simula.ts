// Simulare un utente (docs/simula-utente.md): la finestra di scelta con i dati della persona e la
// barra che resta in basso durante la simulazione. Chiavi «simula.».
import type { Source } from "../types";

export default {
  "simula.open": "Simula un utente",
  "simula.title": "Simula un utente",
  "simula.intro": "Entri in Regia come la persona scelta: vedi quello che vede lei e fai quello che può fare lei. Torni te stesso dalla barra in basso; il registro di audit segna che eri tu.",
  "simula.search": "Cerca per nome, email, ruolo o team",
  "simula.filter.label": "Mostra solo un profilo",
  "simula.filter.all": "Tutti i profili",
  "simula.list": "Persone che puoi simulare",
  "simula.empty": "Nessuna persona corrisponde alla ricerca.",
  "simula.none": "Non ci sono altre persone attive con un accesso. Le aggiungi da Persone e accessi.",
  "simula.enter": "Entra come {name}",
  "simula.current": "La stai già simulando",
  "simula.current.short": "ci sei ora",
  "simula.summary.supplier": "Fornitore {supplier}",

  "simula.card.profiles": "Per Regia è",
  "simula.card.noProfiles": "Nessun profilo particolare: vede le pagine comuni a tutti.",
  "simula.card.roles": "Ruoli",
  "simula.card.viaGroup": "dal gruppo {group}",
  "simula.card.objectRoles": "Ruoli sugli oggetti",
  "simula.card.elements": { one: "{count} elemento", other: "{count} elementi" },
  "simula.card.teams": "Team",
  "simula.card.groups": "Gruppi",
  "simula.card.bodies": "Organi",
  "simula.card.units": "Unità organizzative",
  "simula.card.supplier": "Fornitore",
  "simula.card.lastLogin": "Ultimo accesso {when}",
  "simula.card.neverLogin": "Non è ancora mai entrata",
  "simula.card.admin": "Amministra l'organizzazione: vedresti quello che vedi già.",

  "simula.type.standard": "membro",
  "simula.type.requester": "richiedente del portale",
  "simula.type.guest": "ospite",
  "simula.type.auditor": "auditor",
  "simula.type.service": "account di servizio",
  "simula.type.supplier": "persona di un fornitore",

  "simula.body.chair": "presidente",
  "simula.body.secretary": "segretario",
  "simula.body.member": "membro",
  "simula.unit.manager": "responsabile",
  "simula.unit.finance_ref": "referente di finanza",

  "simula.bar.label": "Simulazione di un utente",
  "simula.bar.as": "Stai vedendo Regia come",
  "simula.bar.change": "Cambia persona",
  "simula.bar.back": "Torna {name}",

  "simula.admin.enter": "Entra come questa persona",
  "simula.audit.by": "simulata da {name}",
} satisfies Source;
