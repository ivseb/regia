import assert from "node:assert/strict";
import { test } from "node:test";
import type { Board, Card } from "../src/api/workApi.ts";
import { applyMove } from "../src/pages/work/boardMove.ts";

const card = (id: string, col: number, lane = ""): Card => ({ id, key: id, title: id, col, lane }) as Card;

// Cinque card nella corsia di Anna, ma in memoria ce n'è una: i totali vengono dal server.
const board = {
  paged: true,
  cards: [card("A-1", 0, "anna"), card("A-2", 1, "")],
  columns: [
    { name: "Da fare", phases: ["Da fare"], count: 7 },
    { name: "In corso", phases: ["In corso"], count: 3 },
  ],
  lanes: [
    { key: "anna", name: "Anna", count: 5 },
    { key: "", name: "Senza assegnatario", count: 5 },
  ],
} as unknown as Board;

test("moving a card keeps the totals of lanes and columns that are only partly loaded", () => {
  const moved = applyMove(board, board.cards[0], 1, "", "assignee");
  assert.deepEqual(
    moved.lanes.map((l) => l.count),
    [4, 6],
  );
  assert.deepEqual(
    moved.columns.map((c) => c.count),
    [6, 4],
  );
});

test("a board without lanes leaves the lanes alone", () => {
  const moved = applyMove(board, board.cards[0], 1, "", "none");
  assert.deepEqual(
    moved.lanes.map((l) => l.count),
    [5, 5],
  );
});
