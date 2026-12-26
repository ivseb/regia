import type { PictureItem, PictureKind } from "../../api/discoveryAssistantApi";

/** Le voci di un tipo: prima quelle che aspettano una persona, in fondo quelle già decise o scartate. */
export function ofKind(items: PictureItem[], kind: PictureKind): PictureItem[] {
  const rank = (x: PictureItem) => (x.mark === "dropped" ? 2 : x.mark === "done" && kind === "conflict" ? 1 : 0);
  return items.filter((x) => x.kind === kind).sort((a, b) => rank(a) - rank(b));
}

/** I fatti raccolti sotto il loro titolo, nell'ordine in cui i titoli compaiono. */
export function byArea(items: PictureItem[]): { area: string; items: PictureItem[] }[] {
  const out = new Map<string, PictureItem[]>();
  for (const x of items) out.set(x.area, [...(out.get(x.area) ?? []), x]);
  return [...out].map(([area, list]) => ({ area, items: list }));
}
