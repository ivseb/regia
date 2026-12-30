// Traduzione inglese di it/settings-device-alerts.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/settings-device-alerts";

export default {
  "settings.deviceAlerts.title": "Alerts on devices",
  "settings.deviceAlerts.text":
    "People can turn on computer or phone alerts from their profile. They always arrive while Regia is open. For them to arrive when Regia is closed too, the server has to write to the service of whoever makes the browser: Google, Microsoft, Apple or Mozilla.",
  "settings.deviceAlerts.privacy":
    "The text leaves encrypted and only says what is waiting for the person, never on which request.",
  "settings.deviceAlerts.on": "On, even when Regia is closed.",
  "settings.deviceAlerts.off": "For now they arrive only while Regia is open.",
  "settings.deviceAlerts.people": {
    one: "One person has turned them on.",
    other: "{count} people have turned them on.",
  },
  "settings.deviceAlerts.nobody": "Nobody has turned them on yet.",
  "settings.deviceAlerts.turnOn": "Turn on when Regia is closed too",
  "settings.deviceAlerts.turnOff": "Turn off when Regia is closed",
  "settings.deviceAlerts.check": "Test the network",
  "settings.deviceAlerts.checking": "Testing…",
  "settings.deviceAlerts.checkHint":
    "Tests from the server the way to each service. Only those of the browsers you use need to answer.",
  "settings.deviceAlerts.service.google": "Google: Chrome, and the other browsers on Android",
  "settings.deviceAlerts.service.microsoft": "Microsoft: Edge",
  "settings.deviceAlerts.service.apple": "Apple: Safari, iPhone and iPad",
  "settings.deviceAlerts.service.mozilla": "Mozilla: Firefox",
  "settings.deviceAlerts.reached": "Reachable",
  "settings.deviceAlerts.blocked": "Not reachable: open {host}, port 443, from the server",
  "settings.deviceAlerts.table": "Browser services",
} satisfies Translation<typeof it>;
