// Lo spostamento di una card sui dati della board già in memoria.
import type { Board, Card, Swimlane } from "../../api/workApi.ts";

/** Applica lo spostamento ai dati in cache (ottimistico): fase, swimlane e posizione. */
export function applyMove(
  b: Board,
  card: Card,
  col: number,
  lane: string,
  swimlane: Swimlane,
  after?: string,
  before?: string,
): Board {
  const cards = b.cards.filter((c) => c.id !== card.id);
  const moved: Card = {
    ...card,
    col,
    state: col !== card.col ? (b.columns[col]?.phases[0] ?? card.state) : card.state,
  };
  if (swimlane !== "none") {
    moved.lane = lane;
    if (swimlane === "assignee") moved.assignee = lane || undefined;
    if (swimlane === "priority") moved.priority = lane || undefined;
    if (swimlane === "epic") moved.epic = lane || undefined;
  }
  let at = cards.length;
  if (before) at = cards.findIndex((c) => c.id === before);
  else if (after) at = cards.findIndex((c) => c.id === after) + 1;
  if (at < 0) at = cards.length;
  cards.splice(at, 0, moved);
  // Board paginata: i totali delle colonne seguono lo spostamento (le card non caricate non si toccano).
  const columns =
    b.paged && col !== card.col
      ? b.columns.map((c, i) =>
          i === card.col ? { ...c, count: c.count - 1 } : i === col ? { ...c, count: c.count + 1 } : c,
        )
      : b.columns;
  // Anche i totali delle corsie comprendono card non caricate: si aggiustano, non si ricontano.
  const from = card.lane ?? "";
  const lanes =
    swimlane !== "none" && lane !== from
      ? b.lanes.map((l) =>
          l.key === from ? { ...l, count: l.count - 1 } : l.key === lane ? { ...l, count: l.count + 1 } : l,
        )
      : b.lanes;
  return { ...b, cards, columns, lanes };
}
