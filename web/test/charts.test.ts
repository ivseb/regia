import assert from "node:assert/strict";
import { test } from "node:test";
import { change, chartQuery, fromSaved, normalize, sameChart, validateChart } from "../src/lib/charts.ts";

const bars = normalize({});

test("a chart with nothing chosen counts open requests by phase", () => {
  assert.deepEqual(bars, { source: "requests", measure: "count", by: "phase", form: "bars" });
});

test("choices that the source cannot count go back to the first one", () => {
  const s = normalize({ source: "vulnerabilities", measure: "budget", by: "phase", form: "bars" });
  assert.equal(s.measure, "count");
  assert.equal(s.by, "application");
  assert.equal(normalize({ source: "salaries" }).source, "requests");
});

test("a line needs time: any other split becomes bars", () => {
  assert.equal(normalize({ by: "team", form: "line" }).form, "bars");
  assert.equal(normalize({ by: "month", form: "line" }).form, "line");
});

test("splitting by month proposes the line, but keeps a table", () => {
  assert.equal(change(bars, { by: "month" }).form, "line");
  assert.equal(change({ ...bars, form: "table" }, { by: "month" }).form, "table");
  assert.equal(change(change(bars, { by: "month" }), { by: "team" }).form, "bars");
});

test("changing source drops the filter of the other one", () => {
  const s = change({ ...bars, filter: "unit-1" }, { source: "vulnerabilities" });
  assert.equal(s.filter, undefined);
  assert.equal(change({ ...bars, filter: "unit-1" }, { measure: "age" }).filter, "unit-1");
});

test("a saved chart comes back as it was", () => {
  const s = normalize({ source: "vulnerabilities", measure: "age", by: "severity", form: "table", filter: "app-1" });
  assert.ok(sameChart(fromSaved({ query: chartQuery(s), settings: { form: s.form } }), s));
  assert.ok(!sameChart({ ...s, form: "bars" }, s));
});

test("the address keeps only what was chosen", () => {
  assert.deepEqual(validateChart({}), {});
  assert.equal(validateChart({ v: "abc" }).source, undefined);
  assert.equal(validateChart({ source: "requests", by: "month" }).by, "month");
});
