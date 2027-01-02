import assert from "node:assert/strict";
import { test } from "node:test";
import { reversedPeriod, withoutGone } from "../src/pages/governance/dashboardPeriod.ts";
import { validDay } from "../src/routeSearch.ts";

test("a period that ends before it starts is recognised, also while the year is being typed", () => {
  assert.ok(reversedPeriod({ from: "2026-05-01", to: "2026-04-30" }));
  assert.ok(reversedPeriod({ from: "2026-05-01", to: "0002-06-30" }));
  assert.ok(!reversedPeriod({ from: "2026-05-01", to: "2026-05-01" }));
  assert.ok(!reversedPeriod({ from: "2026-05-01" }));
  assert.ok(!reversedPeriod({ to: "2026-05-01" }));
});

test("a refused unit leaves the address, the period stays", () => {
  assert.deepEqual(withoutGone({ unit: "Gone", driver: "gone", from: "2026-01-01", to: "2026-02-01" }), {
    from: "2026-01-01",
    to: "2026-02-01",
  });
});

test("a day that does not exist is not a day", () => {
  assert.equal(validDay("2026-02-28"), "2026-02-28");
  for (const v of ["2026-02-31", "2026-13-01", "ieri", 20260228, undefined]) assert.equal(validDay(v), undefined);
});
