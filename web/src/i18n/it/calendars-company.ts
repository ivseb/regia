// Configurazione → Calendari (pages/configuration/Calendars.tsx): giorni lavorativi, chiusure aziendali,
// santo patrono e calendari per sede, team o persona.
import type { Source } from "../types";

export default {
  "calendars.path": "configurazione / calendari",
  "calendars.title": "Calendari",
  "calendars.nav": "Calendari",
  "calendars.intro":
    "Il calendario dice quali giorni si lavora. Lo usano la capacità dei team, le ore attese nei timesheet e le scadenze in giorni lavorativi. Se non cambi niente, vale quello italiano: lunedì-venerdì e festività nazionali.",
  "calendars.readOnly":
    "Puoi vedere i calendari ma non modificarli. Chiedi a chi amministra l'organizzazione, a chi gestisce i budget o al responsabile dell'area Organizzazione.",
  "calendars.list": "Calendari",
  "calendars.new": "Nuovo calendario",
  "calendars.newName": "Nuovo calendario",
  "calendars.default": "Predefinito",
  "calendars.appliesAll": "Chi non ha un altro calendario",
  "calendars.appliesN": { one: "{count} destinatario", other: "{count} destinatari" },
  "calendars.appliesNone": "Nessun destinatario",

  "calendars.name": "Nome",
  "calendars.country": "Paese delle festività nazionali",
  "calendars.country.IT": "Italia",
  "calendars.country.none": "Nessuno: aggiungo io le festività",
  "calendars.national": "Usa le festività nazionali del paese",
  "calendars.nationalHelp":
    "Per l'Italia: Capodanno, Epifania, 25 aprile, 1 maggio, 2 giugno, Ferragosto, Ognissanti, Immacolata, Natale, Santo Stefano e Lunedì dell'Angelo.",

  "calendars.week": "Giorni lavorativi della settimana",
  "calendars.weekHelp":
    "Per esempio anche il sabato, oppure quattro giorni. Le ore settimanali di una persona si dividono sui giorni scelti.",

  "calendars.days": "Giorni speciali",
  "calendars.daysHelp":
    "Chiusure, santo patrono, festività in più e giorni lavorati in via eccezionale. Con «Ogni anno» valgono ogni anno nello stesso giorno.",
  "calendars.daysEmpty": "Nessun giorno speciale.",
  "calendars.kind.patron": "Santo patrono",
  "calendars.kind.closure": "Chiusura aziendale",
  "calendars.kind.holiday": "Festività",
  "calendars.kind.working": "Giorno lavorato",
  "calendars.add.patron": "Aggiungi il santo patrono",
  "calendars.add.closure": "Aggiungi una chiusura",
  "calendars.add.holiday": "Aggiungi una festività",
  "calendars.add.working": "Aggiungi un giorno lavorato",
  "calendars.day.kind": "Tipo",
  "calendars.day.name": "Nome",
  "calendars.day.namePlaceholder": "Per esempio: Sant'Ambrogio",
  "calendars.day.from": "Dal",
  "calendars.day.to": "Al (facoltativo)",
  "calendars.day.yearly": "Ogni anno",
  "calendars.day.remove": "Togli",
  "calendars.day.nameFor": "Nome del giorno speciale {n}",

  "calendars.applies": "A chi si applica",
  "calendars.appliesHelp":
    "Una persona usa, nell'ordine: il calendario scelto per lei, quello della sua sede (anche delle sedi superiori), quello predefinito. Un team usa il calendario scelto per il team, poi quello della sua sede.",
  "calendars.appliesDefault": "Il calendario predefinito vale per chi non ha un altro calendario: non ha destinatari.",
  "calendars.units": "Sedi e unità",
  "calendars.unitsHelp": "Valgono per le persone dell'unità e per i suoi team.",
  "calendars.teams": "Team",
  "calendars.people": "Persone",

  "calendars.preview": "Anteprima del mese",
  "calendars.preview.prev": "Mese precedente",
  "calendars.preview.next": "Mese successivo",
  "calendars.preview.count": { one: "{count} giorno lavorativo", other: "{count} giorni lavorativi" },
  "calendars.preview.workday": "Lavorativo",
  "calendars.preview.weekend": "Non lavorativo",
  "calendars.preview.national": "Festività nazionale",
  "calendars.preview.working": "Lavorato",

  "calendars.change.name": "Nome",
  "calendars.change.country": "Paese",
  "calendars.change.national": "Festività nazionali",
  "calendars.change.week": "Giorni della settimana",
  "calendars.change.days": "Giorno speciale",
  "calendars.change.links": "Destinatari",
  "calendars.change.yearly": "ogni anno",
  "calendars.change.nobody": "nessuno",
  "calendars.impact":
    "I conti dei giorni lavorativi cambiano per i destinatari del calendario: capacità dei team, ore attese dei timesheet e scadenze.",
  "calendars.impactDefault":
    "Il calendario predefinito vale per tutti quelli che non hanno un altro calendario: cambiano capacità dei team, ore attese e scadenze di tutta l'organizzazione.",
  "calendars.publish": "Salva il calendario",
  "calendars.create": "Crea il calendario",

  "calendars.problem.name": "Dai un nome al calendario.",
  "calendars.problem.week": "Scegli almeno un giorno lavorativo della settimana.",
  "calendars.problem.dayName": "Ogni giorno speciale ha bisogno di un nome.",
  "calendars.problem.dayDate": "Ogni giorno speciale ha bisogno di una data.",
  "calendars.problem.dayOrder": "La data finale non può essere prima di quella iniziale.",

  "calendars.remove": "Elimina il calendario",
  "calendars.removeConfirm": "Eliminare il calendario «{name}»? Chi lo usava passa al calendario predefinito.",
  "calendars.removeYes": "Sì, elimina",
  "calendars.removeNo": "Annulla",
} satisfies Source;
