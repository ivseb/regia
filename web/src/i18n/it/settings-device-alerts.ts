// Configurazione → Avvisi: gli avvisi sui dispositivi delle persone.
import type { Source } from "../types";

export default {
  "settings.deviceAlerts.title": "Avvisi sui dispositivi",
  "settings.deviceAlerts.text":
    "Le persone possono attivare dal loro profilo gli avvisi del computer o del telefono. Con Regia aperta arrivano sempre. Perché arrivino anche a Regia chiusa, il server deve scrivere al servizio di chi fa il browser: Google, Microsoft, Apple o Mozilla.",
  "settings.deviceAlerts.privacy":
    "Il testo parte cifrato e dice solo che cosa aspetta la persona, mai su quale richiesta.",
  "settings.deviceAlerts.on": "Accesi anche a Regia chiusa.",
  "settings.deviceAlerts.off": "Per ora arrivano solo con Regia aperta.",
  "settings.deviceAlerts.people": { one: "Una persona li ha attivati.", other: "Li hanno attivati {count} persone." },
  "settings.deviceAlerts.nobody": "Nessuno li ha ancora attivati.",
  "settings.deviceAlerts.turnOn": "Accendi anche a Regia chiusa",
  "settings.deviceAlerts.turnOff": "Spegni a Regia chiusa",
  "settings.deviceAlerts.check": "Prova la rete",
  "settings.deviceAlerts.checking": "Provo…",
  "settings.deviceAlerts.checkHint":
    "Prova dal server la strada verso ogni servizio. Basta che rispondano quelli dei browser che usate.",
  "settings.deviceAlerts.service.google": "Google: Chrome, e gli altri browser su Android",
  "settings.deviceAlerts.service.microsoft": "Microsoft: Edge",
  "settings.deviceAlerts.service.apple": "Apple: Safari, iPhone e iPad",
  "settings.deviceAlerts.service.mozilla": "Mozilla: Firefox",
  "settings.deviceAlerts.reached": "Si raggiunge",
  "settings.deviceAlerts.blocked": "Non si raggiunge: apri {host}, porta 443, dal server",
  "settings.deviceAlerts.table": "Servizi dei browser",
} satisfies Source;
