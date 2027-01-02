/**
 * Le voci in fila per gruppo, con i gruppi in ordine alfabetico; dentro il gruppo resta l'ordine di urgenza del
 * server. Va fatto prima di dividere in pagine: così un gruppo sta tutto insieme, anche quando passa alla pagina dopo.
 */
export function inGroups<T>(items: readonly T[], nameOf: (x: T) => string): T[] {
  return [...byGroup(items, nameOf)].sort((a, b) => a[0].localeCompare(b[0])).flatMap(([, list]) => list);
}

/** I gruppi nell'ordine in cui compaiono. */
export function byGroup<T>(items: readonly T[], nameOf: (x: T) => string): Map<string, T[]> {
  const out = new Map<string, T[]>();
  for (const x of items) {
    const list = out.get(nameOf(x));
    if (list) list.push(x);
    else out.set(nameOf(x), [x]);
  }
  return out;
}
