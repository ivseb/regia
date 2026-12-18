// Configurazione → Calendari (pages/Calendari.tsx): giorni lavorativi, chiusure aziendali,
// santo patrono e calendari per sede, team o persona.
import type { Source } from "../types";

export default {
  "calendari.path": "configurazione / calendari",
  "calendari.title": "Calendari",
  "calendari.nav": "Calendari",
  "calendari.intro":
    "Il calendario dice quali giorni si lavora. Lo usano la capacità dei team, le ore attese nei timesheet e le scadenze in giorni lavorativi. Se non cambi niente, vale quello italiano: lunedì-venerdì e festività nazionali.",
  "calendari.readOnly":
    "Puoi vedere i calendari ma non modificarli. Chiedi a chi amministra l'organizzazione, a chi gestisce i budget o al responsabile dell'area Organizzazione.",
  "calendari.list": "Calendari",
  "calendari.new": "Nuovo calendario",
  "calendari.newName": "Nuovo calendario",
  "calendari.default": "Predefinito",
  "calendari.appliesAll": "Chi non ha un altro calendario",
  "calendari.appliesN": { one: "{count} destinatario", other: "{count} destinatari" },
  "calendari.appliesNone": "Nessun destinatario",

  "calendari.name": "Nome",
  "calendari.country": "Paese delle festività nazionali",
  "calendari.country.IT": "Italia",
  "calendari.country.none": "Nessuno: aggiungo io le festività",
  "calendari.national": "Usa le festività nazionali del paese",
  "calendari.nationalHelp":
    "Per l'Italia: Capodanno, Epifania, 25 aprile, 1 maggio, 2 giugno, Ferragosto, Ognissanti, Immacolata, Natale, Santo Stefano e Lunedì dell'Angelo.",

  "calendari.week": "Giorni lavorativi della settimana",
  "calendari.weekHelp":
    "Per esempio anche il sabato, oppure quattro giorni. Le ore settimanali di una persona si dividono sui giorni scelti.",

  "calendari.days": "Giorni speciali",
  "calendari.daysHelp":
    "Chiusure, santo patrono, festività in più e giorni lavorati in via eccezionale. Con «Ogni anno» valgono ogni anno nello stesso giorno.",
  "calendari.daysEmpty": "Nessun giorno speciale.",
  "calendari.kind.patron": "Santo patrono",
  "calendari.kind.closure": "Chiusura aziendale",
  "calendari.kind.holiday": "Festività",
  "calendari.kind.working": "Giorno lavorato",
  "calendari.add.patron": "Aggiungi il santo patrono",
  "calendari.add.closure": "Aggiungi una chiusura",
  "calendari.add.holiday": "Aggiungi una festività",
  "calendari.add.working": "Aggiungi un giorno lavorato",
  "calendari.day.kind": "Tipo",
  "calendari.day.name": "Nome",
  "calendari.day.namePlaceholder": "Per esempio: Sant'Ambrogio",
  "calendari.day.from": "Dal",
  "calendari.day.to": "Al (facoltativo)",
  "calendari.day.yearly": "Ogni anno",
  "calendari.day.remove": "Togli",
  "calendari.day.nameFor": "Nome del giorno speciale {n}",

  "calendari.applies": "A chi si applica",
  "calendari.appliesHelp":
    "Una persona usa, nell'ordine: il calendario scelto per lei, quello della sua sede (anche delle sedi superiori), quello predefinito. Un team usa il calendario scelto per il team, poi quello della sua sede.",
  "calendari.appliesDefault": "Il calendario predefinito vale per chi non ha un altro calendario: non ha destinatari.",
  "calendari.units": "Sedi e unità",
  "calendari.unitsHelp": "Valgono per le persone dell'unità e per i suoi team.",
  "calendari.teams": "Team",
  "calendari.people": "Persone",

  "calendari.preview": "Anteprima del mese",
  "calendari.preview.prev": "Mese precedente",
  "calendari.preview.next": "Mese successivo",
  "calendari.preview.count": { one: "{count} giorno lavorativo", other: "{count} giorni lavorativi" },
  "calendari.preview.workday": "Lavorativo",
  "calendari.preview.weekend": "Non lavorativo",
  "calendari.preview.national": "Festività nazionale",
  "calendari.preview.working": "Lavorato",

  "calendari.change.name": "Nome",
  "calendari.change.country": "Paese",
  "calendari.change.national": "Festività nazionali",
  "calendari.change.week": "Giorni della settimana",
  "calendari.change.days": "Giorno speciale",
  "calendari.change.links": "Destinatari",
  "calendari.change.yearly": "ogni anno",
  "calendari.change.nobody": "nessuno",
  "calendari.impact":
    "I conti dei giorni lavorativi cambiano per i destinatari del calendario: capacità dei team, ore attese dei timesheet e scadenze.",
  "calendari.impactDefault":
    "Il calendario predefinito vale per tutti quelli che non hanno un altro calendario: cambiano capacità dei team, ore attese e scadenze di tutta l'organizzazione.",
  "calendari.publish": "Salva il calendario",
  "calendari.create": "Crea il calendario",

  "calendari.problem.name": "Dai un nome al calendario.",
  "calendari.problem.week": "Scegli almeno un giorno lavorativo della settimana.",
  "calendari.problem.dayName": "Ogni giorno speciale ha bisogno di un nome.",
  "calendari.problem.dayDate": "Ogni giorno speciale ha bisogno di una data.",
  "calendari.problem.dayOrder": "La data finale non può essere prima di quella iniziale.",

  "calendari.remove": "Elimina il calendario",
  "calendari.removeConfirm": "Eliminare il calendario «{name}»? Chi lo usava passa al calendario predefinito.",
  "calendari.removeYes": "Sì, elimina",
  "calendari.removeNo": "Annulla",
} satisfies Source;
