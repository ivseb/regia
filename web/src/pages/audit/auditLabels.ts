// Etichette del registro di audit: un evento si mostra con una frase, non con il suo codice.
// Le chiavi sono `configurazione.audit.action.<azione>` nei file web/src/i18n/{it,en}/settings-*.ts;
// internal/platform/audit/labels_test.go fallisce se un'azione scritta nel codice Go non ne ha una.
import { lookup } from "../../i18n/core";

// Le righe scritte prima che i codici passassero all'inglese hanno ancora il codice italiano: il
// registro è a catena di hash e non si riscrive. Qui il codice vecchio diventa quello nuovo, solo per
// trovare l'etichetta (internal/platform/audit/area.go ha gli stessi prefissi, per il filtro per area).
const LEGACY_ACTIONS: [string, string][] = [
  ["process.vigore", "process.validity"],
  ["avvio.step.guida", "setup.step.guide"],
  ["avvio.step.incarico", "setup.step.assignment"],
  ["avvio.step.collaudo", "setup.step.trial"],
  ["avvio.", "setup."],
  ["coinvolgi.", "involve."],
  ["azione_pronta.domanda", "ready_action.question"],
  ["azione_pronta.campo", "ready_action.field"],
  ["azione_pronta.norma", "ready_action.regulation"],
  ["azione_pronta.indietro", "ready_action.back"],
  ["azione_pronta.", "ready_action."],
  ["pianodoc.", "docplan."],
];

export function currentAction(action: string): string {
  for (const [old, now] of LEGACY_ACTIONS) {
    if (action === old || (old.endsWith(".") && action.startsWith(old))) return now + action.slice(old.length);
  }
  return action;
}

/** Frase breve per l'azione; se manca la chiave, il codice dell'azione. */
export function actionLabel(action: string): string {
  return lookup(`settings.audit.action.${currentAction(action)}`) ?? action;
}

const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

/**
 * Frase di un intervento d'ufficio da riesaminare. Il server scrive il codice dell'azione e, dopo
 * « · », i dettagli (la fase, il tipo di configurazione): la frase viene dal codice, prima quella
 * dell'intervento d'ufficio e poi quella del registro; dei dettagli restano quelli leggibili.
 */
export function adminReviewLabel(action: string): string {
  const [code, ...details] = action.split(" · ");
  const label = lookup(`byAdmin.azione.${code}`) ?? lookup(`settings.audit.action.${currentAction(code)}`) ?? code;
  // Il tipo di una configurazione sensibile ha il nome che gli dà il «quattro occhi».
  const readable = details.filter((d) => d && !UUID.test(d)).map((d) => lookup(`settings.quattroOcchi.kind.${d}`) ?? d);
  return [label, ...readable].join(" · ");
}

/** Aree del registro, nell'ordine del selettore (le stesse di internal/platform/audit/area.go). */
export const AUDIT_AREAS = [
  "processes",
  "reviews",
  "requirements",
  "devsecops",
  "approvals",
  "portal",
  "governance",
  "risks",
  "grc",
  "finance",
  "people",
  "security",
  "architecture",
  "knowledge",
  "projects",
  "testing",
  "ai",
  "organization",
  "calendars",
  "contents",
] as const;
export type AuditArea = (typeof AUDIT_AREAS)[number];

export function areaLabel(area: string): string {
  return lookup(`settings.audit.area.${area}`) ?? area;
}
