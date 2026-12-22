import { test } from "node:test";
import assert from "node:assert/strict";
import {
  timing,
  coverage,
  incomplete,
  scheduleConflict,
  HOUR,
  type CVEInstall,
  type CriticalCase,
} from "../src/pages/vulnerabilities/vulnOperations.ts";

const t0 = Date.parse("2026-03-28T07:00:00Z");
const at = (hours: number) => new Date(t0 + hours * HOUR).toISOString();
const c: CriticalCase = {
  id: "1",
  cve: "CVE-2026-11111",
  stage: "open",
  package: "example",
  service: "orders",
  first_seen: at(0),
  due_at: at(168),
  closed_at: null,
  exception_until: null,
  assignee: null,
  application_ref: "ARC-1",
  application: "Orders",
  team: null,
  production: 2,
  evidence: 1,
  exposed: 1,
};
test("il confronto a 48 ore attraversa il cambio dell'ora e distingue la soglia al minuto", () => {
  const cutoff = t0 + 48 * HOUR;
  assert.equal(timing(c, t0 + 35 * HOUR), "inTime");
  assert.equal(timing(c, t0 + 36 * HOUR), "soon");
  for (const [minutes, open, closed] of [
    [-1, "soon", "met"],
    [0, "soon", "met"],
    [1, "late", "missed"],
  ] as const) {
    const now = cutoff + minutes * 60_000;
    assert.equal(timing(c, now), open);
    assert.equal(timing({ ...c, stage: "closed", closed_at: new Date(now).toISOString() }, now), closed);
  }
  assert.equal(timing(c, t0 + 60 * HOUR), "late");
  assert.equal(timing({ ...c, stage: "exception" }, t0 + 60 * HOUR), "exception");
  assert.equal(incomplete(c), true);
  assert.equal(incomplete({ ...c, production: 0, evidence: 0 }), true);
  assert.equal(incomplete({ ...c, evidence: 2 }), false);
});
test("la finestra oltre il riferimento simulato o lo SLA va verificata", () => {
  assert.equal(scheduleConflict({ ...c, planned_for: at(49), critical_since: c.first_seen }), true);
  assert.equal(scheduleConflict({ ...c, planned_for: at(48), critical_since: c.first_seen }), false);
  assert.equal(scheduleConflict({ ...c, planned_for: at(49) }), false);
  assert.equal(scheduleConflict({ ...c, planned_for: at(49), due_at: at(24) }), true);
});
test("mai ricevuta, versione assente, scaduta, futura, con rilievi e pulita sono condizioni distinte", () => {
  const i: CVEInstall = {
    application_ref: "ARC-1",
    application: null,
    service_id: "1",
    service: "s",
    environment: "prod",
    production: true,
    version: "1.0",
    since: at(-1),
    has_source: false,
    reports: [],
  };
  const clean = { scanner: "A", at: at(0), received: at(1), findings: 0 };
  assert.equal(coverage(i, t0, 8), "missing");
  assert.equal(coverage({ ...i, has_source: true }, t0, 8), "unseen");
  assert.equal(coverage({ ...i, reports: [clean] }, t0, 8), "clear");
  assert.equal(coverage({ ...i, reports: [clean, { ...clean, scanner: "B", findings: 1 }] }, t0, 8), "findings");
  assert.equal(coverage({ ...i, reports: [clean, { ...clean, scanner: "B", at: at(-193) }] }, t0, 8), "stale");
  assert.equal(coverage({ ...i, reports: [{ ...clean, at: at(1) }] }, t0, 8), "future");
});
