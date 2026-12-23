import { test } from "node:test";
import assert from "node:assert/strict";
import { arcsOf } from "../src/pages/elementPanel/arcs.ts";

test("two returns that share one phase go on different rows", () => {
  const { arcs, rows } = arcsOf([
    { from: 2, to: 0, label: "Rimanda indietro" },
    { from: 3, to: 2, label: "Torna in messa a punto" },
  ]);
  assert.equal(rows, 2);
  assert.notEqual(arcs[0].row, arcs[1].row);
});

test("returns with no phase in common share the row", () => {
  assert.equal(
    arcsOf([
      { from: 1, to: 0, label: "a" },
      { from: 3, to: 2, label: "b" },
    ]).rows,
    1,
  );
});
