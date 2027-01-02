import assert from "node:assert/strict";
import { test } from "node:test";
import { workImpact } from "../src/pages/todo/workImpact.ts";

test("assigned work weighs as much as its place among the priorities", () => {
  const four = [1, 2 / 3, 1 / 3, 0].map(workImpact);
  assert.deepEqual(four.map(Math.round), [20, 15, 10, 5]);
  assert.ok(workImpact(null) > workImpact(0) && workImpact(null) < workImpact(1 / 3));
});
