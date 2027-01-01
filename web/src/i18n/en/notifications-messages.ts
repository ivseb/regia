// Traduzione inglese di it/notifications-messages.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/notifications-messages";

export default {
  "notifications.activity.intro":
    "Notices about what is happening around you. Those that match something still waiting for your action carry an “It's in To do” link: that is where you act.",
  "notifications.activity.inDaFare": "It's in To do",

  "notifications.messages.portalTitle": "Your notifications",
  "notifications.messages.portalIntro":
    "Here is what happened to your requests: when they come back to you, when they are approved or rejected, the comments.",
  "notifications.messages.portalBack": "Back to your requests",
  "notifications.messages.back": "{key} is back with you: see what is needed and send it again",
  "notifications.messages.approved": "{key} has been approved",
  "notifications.messages.closed": "{key} is complete",
  "notifications.messages.stopped": "{key} will not go ahead: {to}",
  "notifications.messages.moved": "{key} moved on: it is now in “{to}”",
  "notifications.messages.groupBack": "Back with you",
  "notifications.messages.groupApproved": "Approved",
  "notifications.messages.groupStopped": "{to}",
  "notifications.messages.groupClosed": "Complete",
  "notifications.messages.groupMoved": "Now in “{to}”",
  "notifications.messages.kind.audit.label": "Audit",
  "notifications.messages.kind.audit.hint": "Evidence requests, answers and findings from the auditor space",
  "notifications.messages.estimateNudge": "{actor} is waiting for the estimate of impact {key}",
  "notifications.messages.docNudge": "{actor} is waiting for the document “{document}” of project {project}",

  "notifications.meeting.notif.label": "Committee meetings",
  "notifications.meeting.notif.hint":
    "A meeting of one of your bodies was scheduled, moved, changed place or was cancelled.",
  "notifications.meeting.notif.scheduled": "{actor} scheduled a meeting of {body} on <b>{date} at {time}</b>",
  "notifications.meeting.notif.series_scheduled":
    "{actor} scheduled <b>{count} meetings</b> of {body}: the first is on <b>{date} at {time}</b>",
  "notifications.meeting.notif.moved":
    "{actor} moved the meeting <b>{title}</b> ({body}) from {before_date} at {before_time} to <b>{date} at {time}</b>",
  "notifications.meeting.notif.relocated":
    "{actor} changed the place or link of the meeting <b>{title}</b> ({body}) on {date} at {time}",
  "notifications.meeting.notif.cancelled":
    "{actor} <d>cancelled</d> the meeting <b>{title}</b> ({body}) on {date} at {time}: {reason}",
  "notifications.meeting.notif.series_moved":
    "{actor} changed <b>{count} meetings</b> of {body}: the first is on <b>{date} at {time}</b>",
  "notifications.meeting.notif.series_cancelled":
    "{actor} <d>cancelled</d> <b>{count} meetings</b> of {body}, from {date}: {reason}",
  "notifications.meeting.notif.booking_removed":
    "{actor} <d>removed</d> {key} from the agenda of {body} on <b>{date}</b>: the booking is cancelled{why}",
  "notifications.meeting.notif.why": ". Reason: {reason}",
  "notifications.meeting.notif.plain": "News about the meeting <b>{title}</b> ({body}) on {date}",
} satisfies Translation<typeof it>;
