import assert from "node:assert/strict";
import test from "node:test";
import { parsePercent, valueView } from "../src/pages/finance/value-model.ts";

const snap = (done: number, pv: number, ev: number, ac: number, eac: number | null) => ({
  period_end: "2026-12-31",
  bac_cents: 1000,
  pv_cents: pv,
  ev_cents: ev,
  ac_cents: ac,
  percent_complete: done,
  cpi: null,
  spi: null,
  eac_cents: eac,
  vac_cents: null,
  manual: false,
  computed_at: "2026-12-27T00:00:00Z",
});
const view = (latest: ReturnType<typeof snap> | null, plan_start: string | null = "2026-01-01") =>
  valueView({ bac_cents: 1000, plan_start, latest });

test("late or ahead only beyond one point of difference", () => {
  assert.equal(view(snap(50, 600, 500, 400, 800))?.pace, "late");
  assert.equal(view(snap(50, 510, 500, 400, 800))?.pace, "onTime");
  assert.equal(view(snap(50, 300, 500, 400, 800))?.pace, "ahead");
});

test("without plan dates the pace is unknown, without a budget there is no comparison", () => {
  const v = view(snap(50, 0, 500, 400, 800), null);
  assert.equal(v?.pace, null);
  assert.equal(v?.planned, null);
  assert.equal(view(null), null);
  assert.equal(view({ ...snap(50, 0, 0, 400, null), bac_cents: 0 }), null);
});

test("final cost is told only when it can be computed", () => {
  assert.deepEqual(view(snap(50, 600, 500, 600, 1200))?.end, { total: 1200, over: 200 });
  assert.equal(view(snap(0, 600, 0, 600, null))?.end, null);
  assert.equal(view(snap(50, 600, 500, 600, 1200))?.extra, 100);
});

test("final cost is never below what the work has already spent and ordered", () => {
  const latest = snap(50, 600, 500, 600, 1200);
  const v = valueView({ bac_cents: 1000, plan_start: "2026-01-01", latest }, 1500);
  assert.deepEqual(v?.end, { total: 1500, over: 500 });
  assert.equal(v?.spent, 600);
  assert.equal(v?.month, "2026-12-31");
});

test("percent reads comma, dot and sign; refuses text and values over 100", () => {
  assert.equal(parsePercent("42,5 %"), 42.5);
  assert.equal(parsePercent("0"), 0);
  for (const bad of ["", "metà", "101", "-3"]) assert.equal(parsePercent(bad), null);
});
