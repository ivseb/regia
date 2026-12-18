// Simulare un utente (docs/impersonate-user.md): la finestra di scelta con i dati della persona e la
// barra che resta in basso durante la simulazione. Chiavi «impersonate.».
import type { Source } from "../types";

export default {
  "impersonate.open": "Simula un utente",
  "impersonate.title": "Simula un utente",
  "impersonate.intro":
    "Scegli una persona per vedere Regia in sola lettura o operare con i suoi permessi. L’audit registra chi ha avviato la sessione. Puoi uscire dalla barra in basso.",
  "impersonate.preview": "Vedi come · sola lettura",
  "impersonate.operational": "Simulazione operativa · modifiche reali",
  "impersonate.warning": "In modalità operativa le modifiche sono reali e vengono registrate anche a tuo nome.",
  "impersonate.search": "Cerca per nome, email, ruolo o team",
  "impersonate.filter.label": "Mostra solo un profilo",
  "impersonate.filter.all": "Tutti i profili",
  "impersonate.list": "Persone che puoi simulare",
  "impersonate.empty": "Nessuna persona corrisponde alla ricerca.",
  "impersonate.none": "Non ci sono altre persone attive con un accesso. Le aggiungi da Persone e accessi.",
  "impersonate.enter": "Opera come {name}",
  "impersonate.current": "La stai già simulando",
  "impersonate.current.short": "ci sei ora",
  "impersonate.summary.supplier": "Fornitore {supplier}",

  "impersonate.card.profiles": "Per Regia è",
  "impersonate.card.noProfiles": "Nessun profilo particolare: vede le pagine comuni a tutti.",
  "impersonate.card.roles": "Ruoli",
  "impersonate.card.viaGroup": "dal gruppo {group}",
  "impersonate.card.objectRoles": "Ruoli sugli oggetti",
  "impersonate.card.elements": { one: "{count} elemento", other: "{count} elementi" },
  "impersonate.card.teams": "Team",
  "impersonate.card.groups": "Gruppi",
  "impersonate.card.bodies": "Organi",
  "impersonate.card.units": "Unità organizzative",
  "impersonate.card.supplier": "Fornitore",
  "impersonate.card.lastLogin": "Ultimo accesso {when}",
  "impersonate.card.neverLogin": "Non è ancora mai entrata",
  "impersonate.card.admin": "Amministra l'organizzazione: vedresti quello che vedi già.",

  "impersonate.type.standard": "membro",
  "impersonate.type.requester": "richiedente del portale",
  "impersonate.type.guest": "ospite",
  "impersonate.type.auditor": "auditor",
  "impersonate.type.service": "account di servizio",
  "impersonate.type.supplier": "persona di un fornitore",

  "impersonate.body.chair": "presidente",
  "impersonate.body.secretary": "segretario",
  "impersonate.body.member": "membro",
  "impersonate.unit.manager": "responsabile",
  "impersonate.unit.finance_ref": "referente di finanza",

  "impersonate.bar.label": "Simulazione di un utente",
  "impersonate.bar.as": "Stai vedendo Regia come",
  "impersonate.bar.change": "Cambia persona",
  "impersonate.bar.back": "Torna {name}",

  "impersonate.admin.enter": "Vedi come o simula",
  "impersonate.audit.by": "simulata da {name}",
} satisfies Source;
