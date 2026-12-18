// Polish after the fourth wave of usability fixes (see it/rifiniture.ts).
import type { Translation } from "../types";
import type it from "../it/rifiniture";

export default {
  "rifiniture.ruoli.changeTitle": "Why are you changing {role}?",
  "rifiniture.ruoli.removeTitle": "Why are you removing {name} from the {role} role?",
  "rifiniture.ruoli.reasonHelp": "The reason stays in the item's history.",
  "rifiniture.storia.motivo": "{text}: “{reason}”",

  "rifiniture.prova.blocco": "Phase lock: {name}",
  "rifiniture.prova.finoA": "editable until {phase}",
  "rifiniture.prova.maiBloccato": "always editable",
  "rifiniture.prova.modo.configured": "set by whoever manages the process",
  "rifiniture.prova.modo.proposed": "proposed, waiting to be accepted",
  "rifiniture.prova.modo.dismissed": "proposal dismissed",
  "rifiniture.prova.modo.default": "those of the starter process",

  "rifiniture.change.nessuna": "No request",

  "rifiniture.seduta.notif.label": "Committee meetings",
  "rifiniture.seduta.notif.hint": "A meeting you take part in was moved, changed place or was cancelled.",
  "rifiniture.seduta.notif.moved":
    "{actor} moved the meeting <b>{title}</b> ({body}) from {before_date} at {before_time} to <b>{date} at {time}</b>",
  "rifiniture.seduta.notif.relocated":
    "{actor} changed the place or link of the meeting <b>{title}</b> ({body}) on {date} at {time}",
  "rifiniture.seduta.notif.cancelled":
    "{actor} <d>cancelled</d> the meeting <b>{title}</b> ({body}) on {date} at {time}: {reason}",
  "rifiniture.seduta.notif.plain": "News about the meeting <b>{title}</b> ({body}) on {date}",

  "rifiniture.condizioni.title": "Approval conditions to meet",
  "rifiniture.condizioni.help": {
    one: "The approval has one open condition: “Start execution” will ask you to confirm and say why.",
    other: "The approval has {count} open conditions: “Start execution” will ask you to confirm and say why.",
  },
  "rifiniture.condizioni.owner": "owner {owner}",
  "rifiniture.condizioni.noOwner": "no owner",
  "rifiniture.condizioni.due": "due {due}",
  "rifiniture.condizioni.late": "overdue since {due}",
  "rifiniture.condizioni.open": "Open the approvals",
} satisfies Translation<typeof it>;
