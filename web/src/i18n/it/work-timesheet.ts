// Timesheet nel motore delle approvazioni e nelle notifiche (area «lavoro»).
import type { Source } from "../types";

export default {
  "work.inbox.timesheetStage": "Timesheet",
  "work.inbox.timesheetOpen": "Timesheet di {name}",
  "work.inbox.timesheetWeek": "settimana {week}",
  "work.notifications.kind.timesheet.label": "Timesheet",
  "work.notifications.kind.timesheet.hint": "Settimane inviate da approvare, esito della tua settimana e riapertura",
  "work.notifications.timesheet.submitted": {
    one: "<b>{member}</b> ha inviato il timesheet della settimana {week} da approvare",
    other: "<b>{member}</b> ha inviato {count} settimane di timesheet da approvare",
  },
  "work.notifications.timesheet.approved": "Timesheet della settimana {week} <b>approvato</b>",
  "work.notifications.timesheet.rejected": "<d>Timesheet respinto</d> per la settimana {week}: {comment}",
  "work.notifications.timesheet.reopened":
    "Timesheet della settimana {week} <f>riaperto</f>: puoi modificarlo e reinviarlo",
  "work.notifications.timesheet.correction":
    "<b>{member}</b> chiede di correggere il timesheet approvato della settimana {week}: {comment}",
  "work.notifications.timesheet.correction_declined":
    "Timesheet della settimana {week} <b>lasciato chiuso</b>: {comment}",
  "work.notifications.timesheet.plain": "Timesheet della settimana {week}",
} satisfies Source;
