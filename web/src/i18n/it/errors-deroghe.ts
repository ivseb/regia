// Errori delle classi di deroga, dei rinnovi e dei piani di rimedio (internal/modules/deadlines, requirements/exception.go, devsecops/vulnplan.go).
import type { Source } from "../types";

export default {
  "errors.validation.waivers.condition_invalid": "La condizione della classe non è valida: {error}",
  "errors.validation.waivers.max_renewals": "Questa classe ammette al massimo {max} rinnovi e ne sono già stati usati {used}: serve una richiesta nuova.",
  "errors.validation.waivers.renew_stage": "Si rinnova una deroga o un'eccezione in vigore, o scaduta da poco.",
  "errors.validation.waivers.renew_window": "Si rinnova negli ultimi {notice} giorni di validità o fino a {grace} giorni dopo la scadenza.",
  "errors.validation.waivers.renew_pending": "C'è già un rinnovo in corso.",
  "errors.validation.waivers.renew_no_findings": "Tutte le vulnerabilità sono già state chiuse: non c'è nulla da rinnovare.",
  "errors.validation.waivers.plan_severity": "Un piano di rimedio si chiede per vulnerabilità alte o critiche.",
  "errors.validation.waivers.plan_critical": "Per le vulnerabilità critiche serve una classe di deroga che ammetta il piano di rimedio.",
  "errors.validation.waivers.plan_steps": "Un piano di rimedio ha da 1 a 20 tappe.",
  "errors.validation.waivers.steps_only_plan": "Le tappe si indicano solo per un piano di rimedio.",
  "errors.validation.waivers.step_action": "Tappa {step}: indica cosa si fa.",
  "errors.validation.waivers.step_due": "Tappa {step}: indica entro quando.",
  "errors.validation.waivers.step_due_range": "Tappa {step}: la scadenza non può superare la data obiettivo del piano ({until}).",
  "errors.validation.waivers.plan_not_active": "Le tappe si segnano quando il piano è in vigore.",
} satisfies Source;
