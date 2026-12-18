// Testi dei gruppi di chiavi «crisis.incident.».
import type { Source } from "../types";

export default {
  // Vista di crisi: anche la notifica al Garante (GDPR) nell'orologio.
  "crisis.incident.gdpr": "GDPR · Notifica al Garante",
  "crisis.incident.gdprExpired":
    "Il termine di 72 ore è passato: la notifica va inviata subito, con i motivi del ritardo.",
  "crisis.incident.gdprWho": "La invia il DPO: {dpos}.",
  "crisis.incident.gdprOpen": "Apri la Vista DPO",
} satisfies Source;
