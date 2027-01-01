import { lookup, type Key, type Params } from "../../i18n/core";
import type { useT } from "../../i18n/react";

export type HistoryTranslator = ReturnType<typeof useT>;

// Campo e valori arrivano dal registro. La chiave nel catalogo dipende dal tipo di evento.
export function historyEntry(
  t: HistoryTranslator,
  field: string | null,
  added: Record<string, unknown> | null,
  removed: Record<string, unknown> | null,
) {
  const h = (k: string, p?: Params) => t(`work.elementsections.h.${k}` as Key, p);
  return { t, h, field, added, removed };
}

export type HistoryEntry = ReturnType<typeof historyEntry>;

/** Mai una chiave tecnica a vista: se non c'è un nome, la chiave diventa una parola. */
export function words(key: string): string {
  return key
    .replace(/\.inverse$|\.attrs$/, "")
    .replace(/[_.]+/g, " ")
    .trim();
}

export const named = (key: string) => lookup(`work.elementsections.${key}`);
export const historyLabel = (key: string) => named(`h.${key}`);
export const decisionName = (d: string) => named(`decision.${d}`) ?? d;
export const roleName = (r: string) => named(`role.${r}`) ?? r;
