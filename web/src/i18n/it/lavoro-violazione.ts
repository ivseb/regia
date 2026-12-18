// Notifica al DPO di una possibile violazione di dati personali (verifica di usabilità, G33): Notifications.tsx.
import type { Source } from "../types";

export default {
  "lavoro.notifications.risk.privacy_breach_possible":
    "<f>Possibile violazione di dati personali</f>: {key}, notifica al Garante entro {due}",
} satisfies Source;
