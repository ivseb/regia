import type { Translation } from "../types";
import type it from "../it/organi-sedute";

export default {
  "organi.finestre.prossime": "Next: {dates}",
  "organi.finestre.altre": " and {count} more",
  "organi.finestre.da": "booked by {name}",
  "organi.finestre.spostaInvece":
    "If you only need another day or time, move the window: the bookings stay valid and whoever made them is told.",
  "organi.finestre.spostaQuesta": "Move this window",

  "organi.sposta.apri": "Change day or time",
  "organi.sposta.aiuto":
    "Choose the series and the new day or time. The windows stay the same, with their bookings: only the when changes. Before confirming you see what moves and who is told.",
  "organi.sposta.aiutoUna": "Change the day or time of this window. The bookings stay valid.",
  "organi.sposta.quale": "Which series",
  "organi.sposta.serie": {
    one: "Every {day} at {time} ({count} window)",
    other: "Every {day} at {time} ({count} windows)",
  },
  "organi.sposta.nuovoGiorno": "New day of the week",
  "organi.sposta.nuovaOra": "New start time",
  "organi.sposta.calcolo": "Checking what changes…",
  "organi.sposta.anteprima": {
    one: "{count} window moves, from {from} to {to}.",
    other: "{count} windows move: the first from {from} to {to}, the last to {last}.",
  },
  "organi.sposta.prenotazioni": { one: "{count} booking stays valid.", other: "{count} bookings stay valid." },
  "organi.sposta.nessunaPrenotazione": "No bookings to move.",
  "organi.sposta.avvisati": {
    zero: "There is nobody to tell.",
    one: "{count} person is told.",
    other: "{count} people are told.",
  },
  "organi.sposta.feste": "Careful: these new dates fall on a holiday or closure day: {dates}.",
  "organi.sposta.conferma": { one: "Move the window", other: "Move the {count} windows" },
  "organi.sposta.fatto": {
    one: "Done: {count} window moved. {notified} people told.",
    other: "Done: {count} windows moved. {notified} people told.",
  },
  "organi.sposta.chiudi": "Close",

  "organi.pubblica.feste": {
    one: "Careful: one date falls on a holiday or closure day: {dates}.",
    other: "Careful: {count} dates fall on a holiday or closure day: {dates}.",
  },
  "organi.pubblica.salta": "Skip holidays and closure days",
  "organi.pubblica.saltate": { one: "{count} holiday date skipped.", other: "{count} holiday dates skipped." },

  "organi.form.obbligatorio": "required",
  "organi.form.tipoScegli": "Choose the type",
  "organi.form.tipoManca": "Choose the body's type: if none fits, “Other body”.",
  "organi.form.nomeManca": "Write the name of the board.",
  "organi.form.presidenteManca": "Choose the chair: every board has one.",

  "organi.assente.presidente": "away until {date}: {name} covers their approvals, but does not chair the meetings",
  "organi.assente.segretario": "away until {date}: {name} covers their approvals, but does not take the minutes",
  "organi.assente.membro": "away until {date}: {name} covers their approvals, but does not vote",
  "organi.assente.elenco": "Away now: {names}.",

  "organi.consegne.apri": "Boards and meetings",
  "organi.consegne.presidente": "Chair of “{title}”",
  "organi.consegne.segretario": "Secretary of “{title}”",
  "organi.consegne.membroVota": "Voting member of “{title}”",
  "organi.consegne.membroSenzaVoto": "Non-voting member of “{title}”",
  "organi.consegne.nota":
    "Chair and secretary pass to the chosen person; members pass with the same voting right. Meetings already set stay: attendance is refreshed when the meeting is convened.",

  "organi.calendario.giaSopra": "This month's meetings are the ones in the “Upcoming meetings” list above.",

  "organi.dove.titolo": "Where this board takes part",
  "organi.dove.nessuna":
    "No “Who approves” rule names “{name}” yet: until you add it to a gate or a rule, it decides nothing.",
  "organi.dove.perTipo": "named by type",
  "organi.dove.ambiguo": "several boards of this type: the first by name decides",
  "organi.dove.inAttesa": {
    one: "{count} request awaits this board's decision.",
    other: "{count} requests await this board's decision.",
  },
  "organi.dove.aggiungi": "Add it to a gate or a “Who approves” rule",

  "organi.archivia.archivia": "Archive",
  "organi.archivia.ripristina": "Restore",
  "organi.archivia.annulla": "Cancel",
  "organi.archivia.archiviaTitolo": "Archive “{name}”?",
  "organi.archivia.archiviaEffetto":
    "You will no longer be able to call meetings or make proposals to this board, and its bookable windows disappear. Past meetings and decisions stay. You can restore it any time.",
  "organi.archivia.regole": {
    one: "One “Who approves” rule names it and will no longer find it: change it before archiving.",
    other: "{count} “Who approves” rules name it and will no longer find it: change them before archiving.",
  },
  "organi.archivia.vaiRegole": "Go to “Who approves”",
  "organi.archivia.ripristinaTitolo": "Restore “{name}”?",
  "organi.archivia.ripristinaEffetto":
    "The board becomes active again: you can call meetings and make proposals to it, and the “Who approves” rules that name it find it again.",
  "organi.archivia.mostra": { one: "Show the archived board", other: "Show the {count} archived boards" },
  "organi.archivia.nascondi": "Hide archived boards",

  "organi.riunisci.doppi": "There are two boards of the same type ({kind}): {names}. They are probably the same board.",
  "organi.riunisci.apri": "Merge these boards",
  "organi.riunisci.tieni": "Keep this board",
  "organi.riunisci.sposta": "Merge into the chosen one the board",
  "organi.riunisci.anteprima":
    "Into “{into}” move from “{from}”: {members} members, {groups} groups, {meetings} meetings and windows (with {bookings} bookings), {proposals} proposals, {steps} pending requests and {rules} “Who approves” rules.",
  "organi.riunisci.segretario": "“{into}” had no secretary: it takes the other board's.",
  "organi.riunisci.presidente": "{name}, who chaired the other board, stays among the members but does not chair.",
  "organi.riunisci.archivia": "“{from}” is archived: you do not lose it, it stays among the archived boards.",
  "organi.riunisci.conferma": "Merge the boards",
  "organi.riunisci.fatto": "Done: “{from}” was merged into “{into}” and archived.",
} satisfies Translation<typeof it>;
