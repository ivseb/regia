// Che cosa non torna in un verbale prima che diventi definitivo: le decisioni arrivate dopo la bozza e i punti senza esito.
import type { AgendaItem } from "../../api";

/** Il momento della bozza da cui nasce il testo: quella sullo schermo se non è ancora salvata, altrimenti quella salvata. */
export const minutesBasis = (onScreen: string | null, saved?: string | null) => onScreen ?? saved ?? null;

/** I punti decisi o corretti dopo la bozza; nessuno se non si sa a quando risale. */
export function decidedAfter<T extends Pick<AgendaItem, "outcome" | "decided_at">>(
  items: T[],
  basis: string | null,
): T[] {
  if (!basis) return [];
  const since = new Date(basis).getTime();
  return items.filter((i) => i.outcome && i.decided_at && new Date(i.decided_at).getTime() > since);
}

export const undecided = <T extends Pick<AgendaItem, "outcome">>(items: T[]): T[] => items.filter((i) => !i.outcome);

export const itemNames = (items: Pick<AgendaItem, "key" | "title">[]) =>
  items.map((i) => `${i.key} ${i.title}`.trim()).join(", ");
