// Errori della modifica sul posto e della registrazione a mano di un rilascio pianificato
// (internal/modules/devsecops/plans_manual.go).
import type { Source } from "../types";

export default {
  "errors.validation.devsecops.plan_in_asset": "Questo rilascio fa parte del rilascio di un asset: si modifica da «Modifica il rilascio» dell'asset.",
  "errors.validation.devsecops.release_manual_future": "La data è nel futuro: si registra un rilascio quando è uscito.",
  "errors.validation.devsecops.manual_needs_application": "Il rilascio pianificato non dice quale applicazione esce: per registrarlo a mano serve l'applicazione.",
  "errors.validation.devsecops.manual_service_required": "L'applicazione ha più servizi ({services}): scegli quale è uscito.",
  "errors.validation.devsecops.manual_gate_failed": "Il gate di rilascio blocca {version} in {environment}: {reasons}",
  "errors.validation.devsecops.release_voided": "La registrazione di questo rilascio è stata annullata.",
  "errors.validation.devsecops.release_not_manual": "Si annulla solo un rilascio registrato a mano: questo è arrivato da una pipeline.",
} satisfies Source;
