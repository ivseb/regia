import type { InventoryEntry } from "../../api/campagnaApi";

export type ClosingGap = {
  /** Ha vinto dei soldi ma il budget non è scritto; prende meno senza un perché; resta fuori perché i soldi finiscono;
   * non ha una stima; è ancora in bozza. */
  kind: "noBudget" | "noReason" | "beyond" | "noEstimate" | "notRanked";
  items: InventoryEntry[];
};

/**
 * Che cosa resta a metà chiudendo la campagna adesso: si dice prima, con i nomi, e si può chiudere lo stesso. Chi è pagato
 * dal suo reparto non è in gara e non c'entra.
 */
export function closingGaps(items: InventoryEntry[]): ClosingGap[] {
  const race = items.filter((i) => i.ranked);
  const estimated = race.filter((i) => i.amount_source !== "none");
  const less = (i: InventoryEntry) => i.amount_cents < i.asked_cents || i.later_cents < i.later_asked_cents;
  const gaps: ClosingGap[] = [
    { kind: "noBudget", items: race.filter((i) => i.inside && i.amount_source === "estimate_high") },
    { kind: "noReason", items: estimated.filter((i) => !i.decided && less(i) && !i.note) },
    { kind: "beyond", items: estimated.filter((i) => !i.inside && !i.not_now) },
    { kind: "noEstimate", items: race.filter((i) => i.amount_source === "none") },
    { kind: "notRanked", items: items.filter((i) => !i.ranked && !i.paid_by) },
  ];
  return gaps.filter((g) => g.items.length > 0);
}
