// Il calendario delle sedute (pages/committees/calendar): chi siede in un organo ne crea, sposta e annulla le sedute,
// e se le ritrova in Outlook, Google o Apple.
import type { Source } from "../types";

export default {
  "bodies.cal.view": "Vista del calendario",
  "bodies.cal.view.month": "Mese",
  "bodies.cal.view.week": "Settimana",
  "bodies.cal.view.list": "Elenco",
  "bodies.cal.today": "Oggi",
  "bodies.cal.prevWeek": "Settimana precedente",
  "bodies.cal.nextWeek": "Settimana successiva",
  "bodies.cal.fromOn": "Da {month} in poi",
  "bodies.cal.which": "Quali organi",
  "bodies.cal.all": "Tutti gli organi",
  "bodies.cal.mine": "I miei organi",
  "bodies.cal.none": "Nessuna seduta in questo periodo.",
  "bodies.cal.goNext": "Vai alla prossima, il {date}",
  "bodies.cal.helpMonth": "Clicca un giorno per aggiungere una seduta, trascinane una per spostarla.",
  "bodies.cal.helpWeek":
    "Clicca un orario libero per aggiungere una seduta, trascinane una per spostarla, tira il bordo in basso per cambiarne la durata.",
  "bodies.cal.newOn": "Nuova seduta il {date}",
  "bodies.cal.change": "Sposta o annulla",
  "bodies.cal.changeOf": "Sposta o annulla «{name}»",

  // Campi
  "bodies.cal.day": "Giorno",
  "bodies.cal.from": "Dalle",
  "bodies.cal.to": "Alle",
  "bodies.cal.durationWrong": "Controlla gli orari: una seduta dura da 5 minuti a 12 ore.",
  "bodies.cal.minutes": "Durata (minuti)",
  "bodies.cal.bookable": "Si può prenotare",
  "bodies.cal.seats": "Iniziative al massimo",
  "bodies.cal.repeat": "Si ripete",
  "bodies.cal.never": "Mai",
  "bodies.cal.everyWeek": "Ogni settimana",
  "bodies.cal.everyTwoWeeks": "Ogni due settimane",
  "bodies.cal.everyMonth": "Ogni mese",
  "bodies.cal.month.first": "Ogni mese, il primo {day}",
  "bodies.cal.month.second": "Ogni mese, il secondo {day}",
  "bodies.cal.month.third": "Ogni mese, il terzo {day}",
  "bodies.cal.month.fourth": "Ogni mese, il quarto {day}",
  "bodies.cal.month.last": "Ogni mese, l'ultimo {day}",
  "bodies.cal.monthSunday.first": "Ogni mese, la prima {day}",
  "bodies.cal.monthSunday.second": "Ogni mese, la seconda {day}",
  "bodies.cal.monthSunday.third": "Ogni mese, la terza {day}",
  "bodies.cal.monthSunday.fourth": "Ogni mese, la quarta {day}",
  "bodies.cal.monthSunday.last": "Ogni mese, l'ultima {day}",
  "bodies.cal.until": "Fino al",

  // Prima di confermare
  "bodies.cal.willCreate": {
    one: "Nasce {count} seduta, {first}.",
    other: "Nascono {count} sedute, da {first} a {last}.",
  },
  "bodies.cal.taken": {
    one: "In {count} data l'organo ha già una seduta a quell'ora: resta com'è.",
    other: "In {count} date l'organo ha già una seduta a quell'ora: restano come sono.",
  },
  "bodies.cal.holidays": {
    one: "Attenzione, è un giorno di festa o di chiusura: {dates}.",
    other: "Attenzione, {count} date sono giorni di festa o di chiusura: {dates}.",
  },
  "bodies.cal.changesMany": { one: "Cambia {count} seduta.", other: "Cambiano {count} sedute." },
  "bodies.cal.cancelsMany": { one: "Si annulla {count} seduta.", other: "Si annullano {count} sedute." },
  "bodies.cal.scope": "Che cosa cambi",
  "bodies.cal.scopeOne": "Solo questa seduta",
  "bodies.cal.scopeSeries": "Tutta la serie ancora da tenere",

  // Azioni
  "bodies.cal.create": "Crea la seduta",
  "bodies.cal.createMany": { one: "Crea {count} seduta", other: "Crea {count} sedute" },
  "bodies.cal.save": "Salva",
  "bodies.cal.move": "Sposta",
  "bodies.cal.moveTitle": "Spostare «{name}»?",
  "bodies.cal.leave": "Lascia com'era",
  "bodies.cal.edit": "Modifica",
  "bodies.cal.open": "Apri la seduta",
  "bodies.cal.download": "Scarica per il mio calendario",
  "bodies.cal.cancelMany": { one: "Annulla {count} seduta", other: "Annulla {count} sedute" },
  "bodies.cal.repeats": "si ripete",
  "bodies.cal.items": {
    zero: "ordine del giorno vuoto",
    one: "{count} punto all'ordine del giorno",
    other: "{count} punti all'ordine del giorno",
  },

  // Fatto
  "bodies.cal.created": { one: "Seduta creata.", other: "Create {count} sedute." },
  "bodies.cal.changed": { one: "Seduta aggiornata.", other: "Aggiornate {count} sedute." },
  "bodies.cal.cancelled": { one: "Seduta annullata.", other: "Annullate {count} sedute." },

  // Chi gestisce il calendario (modulo dell'organo)
  "bodies.cal.by": "Chi gestisce il calendario",
  "bodies.cal.byMembers": "Tutti i membri",
  "bodies.cal.byOfficers": "Solo presidente e segretario",
  "bodies.cal.byHelp":
    "Creare, spostare e annullare le sedute. Ordine del giorno, decisioni e verbale restano a presidente e segretario.",

  // L'indirizzo personale
  "bodies.feed.open": "Aggiungi a Outlook o Google",
  "bodies.feed.what":
    "Un indirizzo tuo da aggiungere al tuo calendario: ci trovi le sedute degli organi in cui siedi, sempre aggiornate. Si modificano solo in Regia.",
  "bodies.feed.yours": "Il tuo indirizzo",
  "bodies.feed.once":
    "Copialo adesso: non si potrà più rileggere. Chi lo conosce vede quando e dove sono le tue sedute, quindi non condividerlo.",
  "bodies.feed.active": "Hai un indirizzo dal {date}.",
  "bodies.feed.lastRead": "Letto l'ultima volta il {date}.",
  "bodies.feed.neverRead": "Nessun calendario l'ha ancora letto.",
  "bodies.feed.outlook": "Outlook: «Aggiungi calendario», poi «Sottoscrivi dal Web».",
  "bodies.feed.google": "Google Calendar: «Altri calendari», poi «Da URL».",
  "bodies.feed.apple": "Calendario di Apple: «File», poi «Nuova iscrizione calendario».",
  "bodies.feed.reach":
    "Outlook sul Web e Google leggono l'indirizzo da Internet: se Regia si apre solo dalla rete aziendale non ci arrivano. In quel caso scarica le singole sedute. L'aggiornamento può richiedere qualche ora.",
  "bodies.feed.create": "Crea il mio indirizzo",
  "bodies.feed.replace": "Crea un indirizzo nuovo",
  "bodies.feed.replaceHelp":
    "Con un indirizzo nuovo quello di prima smette di funzionare: va aggiunto di nuovo al calendario.",
  "bodies.feed.drop": "Spegni l'indirizzo",
} satisfies Source;
