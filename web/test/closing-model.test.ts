import { test } from "node:test";
import assert from "node:assert/strict";
import { closingColumns, closingRows } from "../src/pages/budget/closing-model.ts";
import type { ClosureLine } from "../src/api";

const line = (over: Partial<ClosureLine>): ClosureLine => ({
  allocation_id: "a",
  label: "Area",
  depth: 1,
  kind: "unit",
  policy: "return",
  policy_source: "tenant",
  allocated_cents: 0,
  committed_cents: 0,
  remainder_cents: 0,
  return_cents: 0,
  carry_cents: 0,
  lapse_cents: 0,
  open_orders_cents: 0,
  over_cents: 0,
  ...over,
});

test("the closing table lists only areas with money", () => {
  const rows = closingRows([
    line({}),
    line({ label: "Used", over_cents: 5 }),
    line({ label: "Given", allocated_cents: 10 }),
  ]);
  assert.deepEqual(
    rows.map((r) => r.label),
    ["Used", "Given"],
  );
});

test("the closing table shows only the outcomes that happen", () => {
  assert.deepEqual(closingColumns([line({ return_cents: 3 }), line({})]), ["return"]);
  assert.deepEqual(closingColumns([line({ carry_cents: 3 }), line({ lapse_cents: 1 })]), ["carry", "lapse"]);
  assert.deepEqual(closingColumns([line({})]), []);
});
