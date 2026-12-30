// Profilo: preferenze delle notifiche.
import type { Source } from "../types";

export default {
  "profile.notify.title": "Notifiche",
  "profile.notify.text":
    "Scegli che cosa ricevere e dove. Per le cose che fai tu non arriva mai niente. Un singolo elemento lo silenzi da Attività.",
  "profile.notify.noEmail": "Le email non sono configurate su questo server.",
  "profile.notify.event": "Avviso",
  "profile.notify.inApp": "In Regia",
  "profile.notify.device": "Sul dispositivo",
  "profile.notify.email": "Email",
  "profile.notify.ariaInApp": "{label} in Regia",
  "profile.notify.ariaDevice": "{label} sul dispositivo",
  "profile.notify.ariaEmail": "{label} per email",
  "profile.notify.waiting.title": "Aspettano me",
  "profile.notify.waiting.text": "Firme, valutazioni, scadenze e domande a cui devi rispondere.",
  "profile.notify.work.title": "Riguardano il mio lavoro",
  "profile.notify.work.text": "Ruoli, sedute e cambiamenti su ciò di cui ti occupi.",
  "profile.notify.info.title": "Per conoscenza",
  "profile.notify.info.text": "Commenti e passaggi di ciò che segui, senza niente da fare.",
  "profile.notify.show": { one: "Scegli il singolo avviso", other: "Scegli uno per uno ({count})" },
  "profile.notify.hide": "Chiudi il dettaglio",

  // Chi ha solo il portale non firma e non ha «Attività».
  "profile.notify.portal.text":
    "Scegli quali avvisi ricevere sulle tue richieste. Per le cose che fai tu non arriva mai niente.",
  "profile.notify.portal.waiting": "Quando qualcuno ti cita e gli aggiornamenti sull'avanzamento.",
  "profile.notify.portal.info": "Commenti e passaggi delle tue richieste.",
} satisfies Source;
