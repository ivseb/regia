// Registro di audit: la modifica sul posto e la registrazione a mano di un rilascio pianificato
// (devsecops/plans_manual.go). Stanno in un configurazione-*.ts perché il test
// internal/platform/audit/etichette_test.go le cerca lì.
import type { Source } from "../types";

export default {
  "configurazione.audit.action.devsecops.release_plan.update": "Rilascio pianificato modificato",
  "configurazione.audit.action.devsecops.release.manual": "Rilascio dichiarato a mano, senza pipeline",
} satisfies Source;
