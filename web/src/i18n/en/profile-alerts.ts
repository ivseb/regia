// Traduzione inglese di it/profile-alerts.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/profile-alerts";

export default {
  "profile.alerts.title": "Alerts on this device.",
  "profile.alerts.offClosed":
    "They appear like those of your other applications, even when Regia is closed. They say what is waiting for you, never on which request.",
  "profile.alerts.offOpen":
    "They appear like those of your other applications while Regia is open, even if you are doing something else. They say what is waiting for you, never on which request.",
  "profile.alerts.activate": "Turn on for this device",
  "profile.alerts.denied":
    "The browser is blocking Regia's alerts. Allow them in the site settings, next to the address, and reload the page.",
  "profile.alerts.ios": "On iPhone and iPad install Regia first, then open it from its icon and come back here.",
  "profile.alerts.on": "Alerts are on: {device}.",
  "profile.alerts.connecting": "Connecting this device…",
  "profile.alerts.onClosed": "They arrive even when Regia is closed.",
  "profile.alerts.onOpen": "They arrive while Regia is open, even minimised or in another tab.",
  "profile.alerts.onFailed":
    "For now they arrive only while Regia is open: this browser has not reached the service that delivers them yet. The first time it can take a minute; if it stays like this, it may be the network.",
  "profile.alerts.device": "{browser} on {system}",
  "profile.alerts.test": "Test",
  "profile.alerts.testBody": "It works: Regia alerts reach this device.",
  "profile.alerts.stop": "Turn off here",
  "profile.alerts.outcome.ok":
    "Alert sent. If you do not see it, check that the computer or phone allows browser alerts.",
  "profile.alerts.outcome.gone": "This device no longer receives alerts. Turn them off and on again.",
  "profile.alerts.outcome.refused": "The browser's service refused the alert. Tell whoever administers Regia.",
  "profile.alerts.outcome.unreachable":
    "The Regia server cannot reach this browser's service. Tell whoever administers Regia: it may be the firewall.",
  "profile.alerts.others": "Other devices",
  "profile.alerts.unnamed": "Another browser",
  "profile.alerts.since": "On since {date}",
  "profile.alerts.failing": "On since {date}, but the last alert was not sent",
  "profile.alerts.remove": "Remove",
  "profile.alerts.removeNamed": "Remove {name}",
} satisfies Translation<typeof it>;
