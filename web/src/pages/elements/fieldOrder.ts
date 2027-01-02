import type { FieldConfig } from "../../api/fieldsApi";

/** Il posto del campo nel tipo; chi non è associato al tipo va in fondo. */
export function ordOf(f: FieldConfig, type: string): number {
  return f.types.find((a) => a.type === type)?.ordinal ?? 9999;
}

/**
 * I campi in uso di un tipo, in ordine. «Ordine dei campi» lavora sempre su tutti, anche mentre si cerca: salvare
 * l'ordine dei soli campi trovati li rinumererebbe da capo, mescolandoli con gli altri.
 */
export function fieldsInOrder(items: FieldConfig[], type: string): FieldConfig[] {
  return items
    .filter((f) => !f.archived && f.types.some((a) => a.type === type))
    .sort((a, b) => ordOf(a, type) - ordOf(b, type));
}
