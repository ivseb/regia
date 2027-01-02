/** Le voci nell'ordine in cui si leggono: un gruppo dopo l'altro. Chi sta in un gruppo che non si mostra non c'è. */
export const inGroupOrder = <T extends { group: string }>(items: readonly T[], groups: readonly string[]): T[] =>
  groups.flatMap((g) => items.filter((i) => i.group === g));
