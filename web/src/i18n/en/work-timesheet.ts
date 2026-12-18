// Traduzione inglese di it/work-timesheet.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/work-timesheet";

export default {
  "work.inbox.timesheetStage": "Timesheet",
  "work.inbox.timesheetOpen": "{name}'s timesheet",
  "work.inbox.timesheetWeek": "week {week}",
  "work.notifications.kind.timesheet.label": "Timesheet",
  "work.notifications.kind.timesheet.hint": "Weeks sent for approval, the outcome of your week, and reopening",
  "work.notifications.timesheet.submitted": {
    one: "<b>{member}</b> sent the timesheet for {week} for approval",
    other: "<b>{member}</b> sent {count} timesheet weeks for approval",
  },
  "work.notifications.timesheet.approved": "Timesheet for {week} <b>approved</b>",
  "work.notifications.timesheet.rejected": "<d>Timesheet rejected</d> for {week}: {comment}",
  "work.notifications.timesheet.reopened": "Timesheet for {week} <f>reopened</f>: you can edit and resubmit it",
  "work.notifications.timesheet.correction":
    "<b>{member}</b> asks to correct the approved timesheet for the week {week}: {comment}",
  "work.notifications.timesheet.correction_declined": "Timesheet for the week {week} <b>kept closed</b>: {comment}",
  "work.notifications.timesheet.plain": "Timesheet for {week}",
} satisfies Translation<typeof it>;
