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
  assert.equal(normalize({ source: "releases" }).form, "line");
  assert.equal(normalize({ by: "month", form: "bars" }).form, "bars");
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

test("releases and hours look at a period, the others at what is open now", () => {
  assert.deepEqual(change(bars, { source: "releases" }), {
    source: "releases",
    measure: "count",
    by: "month",
    form: "line",
    months: 12,
  });
  assert.equal(normalize({ source: "hours", months: "6" }).months, 6);
  assert.equal(normalize({ source: "hours", months: "7" }).months, 3);
  assert.equal(normalize({ source: "projects", months: "6" }).months, undefined);
});

test("changing source starts again from its own choices", () => {
  const late = normalize({ source: "projects", measure: "late", by: "month", form: "line" });
  assert.equal(change(late, { source: "vulnerabilities" }).by, "application");
  assert.equal(change({ ...bars, form: "table" }, { source: "releases" }).form, "table");
});

test("a share is not split by what it already says", () => {
  assert.equal(normalize({ source: "releases", measure: "failed", by: "outcome" }).by, "month");
  assert.equal(normalize({ source: "hours", measure: "estimate", by: "person" }).by, "request");
  assert.equal(normalize({ source: "hours", measure: "hours", by: "person" }).by, "person");
});

test("the period travels with the saved chart", () => {
  const s = normalize({ source: "hours", measure: "hours", by: "team", form: "bars", months: 6 });
  assert.match(chartQuery(s), /months=6/);
  assert.ok(sameChart(fromSaved({ query: chartQuery(s), settings: { form: s.form } }), s));
});
