// Registro di audit in parole (quinta ondata di correzioni di usabilità): l'oggetto di una voce
// con il suo tipo, la chiave e il nome («Passo di approvazione · WEB-12 Rinnovo del portale»)
// invece di «approval_step 01a238e8-…», e i dettagli come righe «Motivazione: …» invece del JSON.
// I nomi arrivano dal server (GET /audit, campo entities). Funzioni pure, provate con `pnpm test`.
import { lookup, tr } from "../i18n/core.ts";

export type AuditEntity = { key?: string; name: string };
export type AuditEntities = Record<string, AuditEntity>;

const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

/** La traduzione se c'è, altrimenti null. */
const maybe = (k: string): string | null => lookup(k) ?? null;

/** Il nome del tipo di oggetto («Passo di approvazione»), o il codice leggibile se non è noto. */
export function entityTypeLabel(type: string): string {
  return maybe(`usabilita.c5.audit.tipo.${type}`) ?? type.replace(/[_.]/g, " ");
}

/** Chiave e nome di un oggetto noto; null se il server non l'ha ritrovato. */
export function entityName(id: string, entities: AuditEntities | undefined): string | null {
  const e = entities?.[id];
  if (!e || !e.name) return null;
  return e.key ? `${e.key} · ${e.name}` : e.name;
}

/** L'oggetto della voce: tipo e nome; senza nome, tipo e identificativo. */
export function entityText(type: string, id: string, entities: AuditEntities | undefined): string {
  const name = entityName(id, entities);
  return name ? `${entityTypeLabel(type)} · ${name}` : `${entityTypeLabel(type)} ${id}`;
}

/** Il nome leggibile di un campo dei dettagli. */
export function fieldLabel(field: string): string {
  const v = maybe(`usabilita.c5.audit.campo.${field}`);
  if (v) return v;
  const s = field.replace(/[_.]/g, " ");
  return s.charAt(0).toUpperCase() + s.slice(1);
}

function valueText(v: unknown, entities: AuditEntities | undefined): string {
  if (v === null || v === undefined || v === "") return "—";
  if (typeof v === "boolean") return v ? tr("usabilita.c5.audit.si") : tr("usabilita.c5.audit.no");
  if (typeof v === "number") return v.toLocaleString();
  if (typeof v === "string") return UUID.test(v) ? (entityName(v, entities) ?? v) : v;
  if (Array.isArray(v)) return v.length === 0 ? "—" : v.map((x) => valueText(x, entities)).join(", ");
  if (typeof v === "object") {
    return Object.entries(v as Record<string, unknown>)
      .map(([k, x]) => `${fieldLabel(k).toLowerCase()} ${valueText(x, entities)}`)
      .join("; ");
  }
  return String(v);
}

/** I dettagli come righe «etichetta: valore», con i nomi al posto degli identificativi. */
export function detailLines(
  payload: Record<string, unknown> | null | undefined,
  entities: AuditEntities | undefined,
): { label: string; value: string }[] {
  return Object.entries(payload ?? {}).map(([k, v]) => ({ label: fieldLabel(k), value: valueText(v, entities) }));
}
