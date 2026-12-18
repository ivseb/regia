// Traduzione inglese di it/committees-meetings.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/committees-meetings";

export default {
  "committees.meetingActions.nonSposta": "This decision stays in the meeting records and does not move the request.",
  "committees.meetingActions.serve": "To move it forward the “{stage}” approval is needed, decided by {who}.",
  "committees.meetingActions.serveSenzaNomi":
    "To move it forward the “{stage}” approval is needed, which has no approvers yet: ask whoever configures approvals.",
  "committees.meetingActions.nessunaAperta":
    "There is no open approval on the request: whoever follows it moves it forward from its page.",
  "committees.meetingActions.apriRichiesta": "Open {key}",
  "committees.meetingActions.dopo": "The decision is on record: the request stays in “{state}”.",
  "committees.meetingActions.presente": "You will be marked present; mark the others in the attendance.",
  "committees.meetingActions.fuoriData":
    "The meeting is scheduled for {date}, not today. If you start it now it is recorded as held today.",
  "committees.meetingActions.iniziaComunque": "Start anyway",

  "committees.openConditions.title": "Approval conditions to meet",
  "committees.openConditions.help": {
    one: "The approval has one open condition: “Start execution” will ask you to confirm and say why.",
    other: "The approval has {count} open conditions: “Start execution” will ask you to confirm and say why.",
  },
  "committees.openConditions.owner": "owner {owner}",
  "committees.openConditions.noOwner": "no owner",
  "committees.openConditions.due": "due {due}",
  "committees.openConditions.late": "overdue since {due}",
  "committees.openConditions.open": "Open the approvals",
} satisfies Translation<typeof it>;
