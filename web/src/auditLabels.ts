// Etichette del registro di audit: un evento si mostra con una frase, non con il suo codice.
// Le chiavi sono `configurazione.audit.action.<azione>` nei file web/src/i18n/{it,en}/configurazione-*.ts;
// internal/platform/audit/etichette_test.go fallisce se un'azione scritta nel codice Go non ne ha una.
import { lookup } from "./i18n/core";

/** Frase breve per l'azione; se manca la chiave, il codice dell'azione. */
export function actionLabel(action: string): string {
  return lookup(`configurazione.audit.action.${action}`) ?? action;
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
  return lookup(`configurazione.audit.area.${area}`) ?? area;
}
