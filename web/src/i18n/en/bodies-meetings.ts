// Traduzione inglese di it/bodies-meetings.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/bodies-meetings";

export default {
  "bodies.finestre.prossime": "Next: {dates}",
  "bodies.finestre.altre": " and {count} more",
  "bodies.finestre.da": "booked by {name}",
  "bodies.finestre.spostaInvece":
    "If you only need another day or time, move the window: the bookings stay valid and whoever made them is told.",
  "bodies.finestre.spostaQuesta": "Move this window",

  "bodies.sposta.apri": "Change day or time",
  "bodies.sposta.aiuto":
    "Choose the series and the new day or time. The windows stay the same, with their bookings: only the when changes. Before confirming you see what moves and who is told.",
  "bodies.sposta.aiutoUna": "Change the day or time of this window. The bookings stay valid.",
  "bodies.sposta.quale": "Which series",
  "bodies.sposta.serie": {
    one: "Every {day} at {time} ({count} window)",
    other: "Every {day} at {time} ({count} windows)",
  },
  "bodies.sposta.nuovoGiorno": "New day of the week",
  "bodies.sposta.nuovaOra": "New start time",
  "bodies.sposta.calcolo": "Checking what changes…",
  "bodies.sposta.anteprima": {
    one: "{count} window moves, from {from} to {to}.",
    other: "{count} windows move: the first from {from} to {to}, the last to {last}.",
  },
  "bodies.sposta.prenotazioni": { one: "{count} booking stays valid.", other: "{count} bookings stay valid." },
  "bodies.sposta.nessunaPrenotazione": "No bookings to move.",
  "bodies.sposta.avvisati": {
    zero: "There is nobody to tell.",
    one: "{count} person is told.",
    other: "{count} people are told.",
  },
  "bodies.sposta.feste": "Careful: these new dates fall on a holiday or closure day: {dates}.",
  "bodies.sposta.conferma": { one: "Move the window", other: "Move the {count} windows" },
  "bodies.sposta.fatto": {
    one: "Done: {count} window moved. {notified} people told.",
    other: "Done: {count} windows moved. {notified} people told.",
  },
  "bodies.sposta.chiudi": "Close",

  "bodies.pubblica.feste": {
    one: "Careful: one date falls on a holiday or closure day: {dates}.",
    other: "Careful: {count} dates fall on a holiday or closure day: {dates}.",
  },
  "bodies.pubblica.salta": "Skip holidays and closure days",
  "bodies.pubblica.saltate": { one: "{count} holiday date skipped.", other: "{count} holiday dates skipped." },

  "bodies.form.obbligatorio": "required",
  "bodies.form.tipoScegli": "Choose the type",
  "bodies.form.tipoManca": "Choose the body's type: if none fits, “Other body”.",
  "bodies.form.nomeManca": "Write the name of the board.",
  "bodies.form.presidenteManca": "Choose the chair: every board has one.",

  "bodies.assente.presidente": "away until {date}: {name} covers their approvals, but does not chair the meetings",
  "bodies.assente.segretario": "away until {date}: {name} covers their approvals, but does not take the minutes",
  "bodies.assente.membro": "away until {date}: {name} covers their approvals, but does not vote",
  "bodies.assente.elenco": "Away now: {names}.",

  "bodies.consegne.apri": "Boards and meetings",
  "bodies.consegne.presidente": "Chair of “{title}”",
  "bodies.consegne.segretario": "Secretary of “{title}”",
  "bodies.consegne.membroVota": "Voting member of “{title}”",
  "bodies.consegne.membroSenzaVoto": "Non-voting member of “{title}”",
  "bodies.consegne.nota":
    "Chair and secretary pass to the chosen person; members pass with the same voting right. Meetings already set stay: attendance is refreshed when the meeting is convened.",

  "bodies.calendario.giaSopra": "This month's meetings are the ones in the “Upcoming meetings” list above.",

  "bodies.dove.titolo": "Where this board takes part",
  "bodies.dove.nessuna":
    "No “Who approves” rule names “{name}” yet: until you add it to a gate or a rule, it decides nothing.",
  "bodies.dove.perTipo": "named by type",
  "bodies.dove.ambiguo": "several boards of this type: the first by name decides",
  "bodies.dove.inAttesa": {
    one: "{count} request awaits this board's decision.",
    other: "{count} requests await this board's decision.",
  },
  "bodies.dove.aggiungi": "Add it to a gate or a “Who approves” rule",

  "bodies.archivia.archivia": "Archive",
  "bodies.archivia.ripristina": "Restore",
  "bodies.archivia.annulla": "Cancel",
  "bodies.archivia.archiviaTitolo": "Archive “{name}”?",
  "bodies.archivia.archiviaEffetto":
    "You will no longer be able to call meetings or make proposals to this board, and its bookable windows disappear. Past meetings and decisions stay. You can restore it any time.",
  "bodies.archivia.regole": {
    one: "One “Who approves” rule names it and will no longer find it: change it before archiving.",
    other: "{count} “Who approves” rules name it and will no longer find it: change them before archiving.",
  },
  "bodies.archivia.vaiRegole": "Go to “Who approves”",
  "bodies.archivia.ripristinaTitolo": "Restore “{name}”?",
  "bodies.archivia.ripristinaEffetto":
    "The board becomes active again: you can call meetings and make proposals to it, and the “Who approves” rules that name it find it again.",
  "bodies.archivia.mostra": { one: "Show the archived board", other: "Show the {count} archived boards" },
  "bodies.archivia.nascondi": "Hide archived boards",

  "bodies.riunisci.doppi": "There are two boards of the same type ({kind}): {names}. They are probably the same board.",
  "bodies.riunisci.apri": "Merge these boards",
  "bodies.riunisci.tieni": "Keep this board",
  "bodies.riunisci.sposta": "Merge into the chosen one the board",
  "bodies.riunisci.anteprima":
    "Into “{into}” move from “{from}”: {members} members, {groups} groups, {meetings} meetings and windows (with {bookings} bookings), {proposals} proposals, {steps} pending requests and {rules} “Who approves” rules.",
  "bodies.riunisci.segretario": "“{into}” had no secretary: it takes the other board's.",
  "bodies.riunisci.presidente": "{name}, who chaired the other board, stays among the members but does not chair.",
  "bodies.riunisci.archivia": "“{from}” is archived: you do not lose it, it stays among the archived boards.",
  "bodies.riunisci.conferma": "Merge the boards",
  "bodies.riunisci.fatto": "Done: “{from}” was merged into “{into}” and archived.",
} satisfies Translation<typeof it>;
