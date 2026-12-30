// Traduzione inglese di it/profile-notifications.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/profile-notifications";

export default {
  "profile.notify.title": "Notifications",
  "profile.notify.text":
    "Choose what to receive and where. You never get anything for your own actions. To silence a single item, use Activity.",
  "profile.notify.noEmail": "Email isn't set up on this server.",
  "profile.notify.event": "Notification",
  "profile.notify.inApp": "In Regia",
  "profile.notify.device": "On device",
  "profile.notify.email": "Email",
  "profile.notify.ariaInApp": "{label} in Regia",
  "profile.notify.ariaDevice": "{label} on device",
  "profile.notify.ariaEmail": "{label} by email",
  "profile.notify.waiting.title": "Waiting for me",
  "profile.notify.waiting.text": "Approvals, assessments, deadlines and questions you need to answer.",
  "profile.notify.work.title": "About my work",
  "profile.notify.work.text": "Roles, meetings and changes to what you take care of.",
  "profile.notify.info.title": "For information",
  "profile.notify.info.text": "Comments and stage changes on what you follow, with nothing to do.",
  "profile.notify.show": { one: "Choose the single notification", other: "Choose one by one ({count})" },
  "profile.notify.hide": "Close the details",

  "profile.notify.portal.text":
    "Choose which notices to receive about your requests. You never get anything for your own actions.",
  "profile.notify.portal.waiting": "When someone mentions you, and progress updates.",
  "profile.notify.portal.info": "Comments and stage changes on your requests.",
} satisfies Translation<typeof it>;
