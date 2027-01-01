import { test } from "node:test";
import assert from "node:assert/strict";
import type { FieldLock } from "../src/api/blocksApi.ts";
import {
  changeQuarter,
  demandChanges,
  demandFields,
  estimateReview,
  fromDemand,
  lockNotes,
  type DemandDataView,
} from "../src/pages/demand/demandDataModel.ts";

const demand: DemandDataView = {
  requesting_unit_id: "one",
  requesting_unit: "Unit",
  driver: "regulatory",
  is_mandatory: true,
  regulatory_deadline: "2027-01-08T00:00:00Z",
  desired_date: "2027-01-02",
  period_from: "2026-Q4",
  period_to: "2027-Q2",
  estimate_low_cents: 50_000,
  estimate_high_cents: 100_055,
  estimate_effort_days: 4.5,
  approved_cents: 105_000,
  currency: "EUR",
};
const form = fromDemand(demand);

test("a saved demand round-trips without sending unchanged fields", () => {
  assert.equal(form.deadline, "2027-01-08");
  assert.deepEqual(demandChanges(demand, form), {});
  assert.deepEqual(demandChanges(demand, { ...form, low: "500,00", days: "4,5", reason: "  " }), {});
});

test("clearing an estimate is explicit and zero is a value", () => {
  assert.deepEqual(demandChanges(demand, { ...form, low: "", high: "", days: " " }), {
    clear: ["estimate_low_cents", "estimate_high_cents", "estimate_effort_days"],
  });
  assert.deepEqual(demandChanges(demand, { ...form, low: "0", high: "1000,56", days: "0" }), {
    estimate_low_cents: 0,
    estimate_high_cents: 100_056,
    estimate_effort_days: 0,
  });
  const empty = { ...demand, estimate_low_cents: null, estimate_high_cents: null, estimate_effort_days: null };
  assert.deepEqual(demandChanges(empty, fromDemand(empty)), {});
});

test("dates and driver can be removed and the reason is trimmed", () => {
  const change = { ...form, deadline: "", desired: "", driver: "", mandatory: false, reason: "  reason  " };
  assert.deepEqual(demandChanges(demand, change), {
    regulatory_deadline: "",
    desired_date: "",
    driver: "",
    is_mandatory: false,
    reason: "reason",
  });
  assert.equal(estimateReview({ ...demand, approved_cents: null }, change).needReason, true);
});

test("a period is changed and cleared as a pair", () => {
  const from = changeQuarter(form, "from", "2027-Q3");
  assert.deepEqual(from, { from: "2027-Q3", to: "2027-Q3" });
  assert.deepEqual(changeQuarter(form, "to", "2026-Q1"), { from: "2026-Q1", to: "2026-Q1" });
  assert.deepEqual(demandChanges(demand, { ...form, ...changeQuarter(form, "to", "2028-Q1") }), {
    period_from: form.from,
    period_to: "2028-Q1",
  });
  for (const side of ["from", "to"] as const) {
    assert.deepEqual(demandChanges(demand, { ...form, ...changeQuarter(form, side, "") }), {
      period_from: "",
      period_to: "",
    });
  }
});

test("only changes to approved amounts require a cost explanation", () => {
  assert.deepEqual(estimateReview(demand, { ...form, high: "1100" }), {
    approved: 105_000,
    over: 5_000,
    needReason: true,
  });
  assert.equal(estimateReview(demand, { ...form, low: "" }).needReason, true);
  assert.equal(estimateReview(demand, { ...form, days: "12" }).needReason, false);
  assert.deepEqual(estimateReview({ ...demand, approved_cents: null }, { ...form, high: "1100" }), {
    approved: null,
    over: 0,
    needReason: false,
  });
});

const lock = (key: string, correctable = false): FieldLock => ({
  key,
  name: key,
  phase: "approved",
  until: "draft",
  correctable,
});
const canCorrect = (field: FieldLock) => !!field.correctable;

test("ordinary edits preserve all locks and a correction opens only the permitted part of the estimate", () => {
  const view = {
    ...demand,
    locks: {
      estimate_min: lock("estimate_min", true),
      estimate_max: lock("estimate_max"),
      person_days: lock("person_days", true),
    },
  };
  assert.deepEqual(demandFields(view, "", canCorrect).locked, ["low", "high", "days"]);
  assert.deepEqual(demandFields(view, "estimate", canCorrect), { editable: ["low"], locked: ["high"] });
  assert.deepEqual(demandFields(view, "days", canCorrect), { editable: ["days"], locked: [] });
  assert.deepEqual(
    demandFields(view, "estimate", () => false),
    { editable: [], locked: ["low", "high"] },
  );
});

test("both quarters share one lock and remediation notes group only matching restrictions", () => {
  const view = {
    ...demand,
    locks: {
      period: lock("period", true),
      driver: lock("driver"),
      unit: lock("unit"),
      mandatory: { ...lock("mandatory"), correct_by: ["owner"] },
      desired_date: { ...lock("desired_date"), until: "start" },
    },
  };
  assert.deepEqual(demandFields(view, "period", canCorrect), { editable: ["from", "to"], locked: [] });
  assert.deepEqual(
    demandFields(view, "period", () => false),
    { editable: [], locked: ["from", "to"] },
  );
  assert.deepEqual(
    lockNotes(view, canCorrect).map((note) => note.names),
    [["driver", "unit"], ["mandatory"], ["desired_date"]],
  );
});
