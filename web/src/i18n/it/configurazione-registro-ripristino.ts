// Registro di audit: etichette delle azioni dei ripristini («Torna a questa versione»).
// Una frase breve al participio, per chi non è tecnico. Il test internal/platform/audit/etichette_test.go
// fallisce se manca l'etichetta it o en di un'azione.
import type { Source } from "../types";

export default {
  "configurazione.audit.action.process.version_restore": "Versione del processo riportata in bozza",
} satisfies Source;
