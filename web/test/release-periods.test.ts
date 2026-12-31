// I periodi di sblocco di un anno mentre si scrivono (pages/budget/release-periods-model.ts).
import assert from "node:assert/strict";
import test from "node:test";
import { nextPeriod, periodProblem } from "../src/pages/budget/release-periods-model.ts";

const year = { start_date: "2027-01-01", end_date: "2027-12-31" };
const p = (starts_on: string, ends_on: string) => ({ starts_on, ends_on });

test("a period is any range of days inside the year", () => {
  assert.equal(periodProblem(p("2027-02-10", "2027-03-25"), [], year), null);
  assert.equal(periodProblem(p("2027-02-10", "2027-02-10"), [p("2027-02-01", "2027-02-28")], year), null);
  assert.equal(periodProblem(p("2027-02-10", ""), [], year), "missing");
  assert.equal(periodProblem(p("2027-02-10", "2027-02-09"), [], year), "order");
  assert.equal(periodProblem(p("2027-12-10", "2028-01-09"), [], year), "outside");
  assert.equal(periodProblem(p("2027-02-10", "2027-03-09"), [p("2027-02-10", "2027-02-11")], year), "same");
});

test("the proposed period is the first month after the last one, then any free month", () => {
  assert.deepEqual(nextPeriod([], year), p("2027-01-01", "2027-01-31"));
  assert.deepEqual(nextPeriod([p("2027-01-10", "2027-02-15")], year), p("2027-03-01", "2027-03-31"));
  assert.deepEqual(nextPeriod([p("2027-02-01", "2027-12-31")], year), p("2027-01-01", "2027-01-31"));
  assert.equal(nextPeriod([p("2027-01-01", "2027-12-31")], year), null);
  const split = { start_date: "2027-07-15", end_date: "2028-07-14" };
  assert.deepEqual(nextPeriod([], split), p("2027-07-15", "2027-07-31"));
  assert.deepEqual(nextPeriod([p("2027-07-15", "2028-06-30")], split), p("2028-07-01", "2028-07-14"));
});
