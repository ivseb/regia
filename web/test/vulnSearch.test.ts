// L'indirizzo di «Vulnerabilità» tiene i filtri: si condivide, torna con «indietro» e si azzera davvero.
import { test } from "node:test";
import assert from "node:assert/strict";
import {
  openView,
  sourceOf,
  validateVulnSearch,
  withFilter,
  withoutFilters,
  type VulnSearch,
} from "../src/pages/vulnerabilities/vulnSearch.ts";

const list = (s: Record<string, unknown>) => validateVulnSearch({ view: "list", ...s });

test("the exposures to handle open from the address, for everyone or only mine", () => {
  assert.deepEqual(validateVulnSearch({ exposure: "open", mine: "1" }), { exposure: "open", mine: true });
  assert.deepEqual(validateVulnSearch({ mine: "1" }), {});
  assert.deepEqual(list({ exposure: "open", mine: "1" }), { view: "list" });
});

test("the address keeps application, severity, stage and sort of the list", () => {
  const s = list({ app: "a1", severity: "high,critical,boh", stage: "closed", sort: "age", source: "internal" });
  assert.deepEqual(s, {
    view: "list",
    app: "a1",
    severity: "critical,high",
    stage: "closed",
    sort: "age",
    source: "internal",
  });
  assert.deepEqual(list({ stage: "untriaged", sort: "epss" }), { view: "list" });
  assert.deepEqual(validateVulnSearch({ view: "cve", stage: "untriaged", sort: "epss" }), {
    view: "cve",
    stage: "untriaged",
    sort: "epss",
  });
});

test("without a view the address belongs to the actions page, a text opens the list", () => {
  assert.deepEqual(validateVulnSearch({ app: "APP-1", all: "1", severity: "high" }), { app: "APP-1", all: true });
  assert.deepEqual(validateVulnSearch({ q: "APP-1" }), { view: "list", q: "APP-1" });
  assert.deepEqual(validateVulnSearch({ q: 2024 }), { view: "list", q: "2024" });
});

test("a link to one application or CVE looks at every source, a choice made in the page stays", () => {
  assert.equal(sourceOf(list({ q: "CVE-2026-1" }), "internal"), "");
  assert.equal(sourceOf(list({ app: "a1" }), "internal"), "");
  assert.equal(sourceOf(list({}), "internal"), "internal");
  // Scrivere nel campo di ricerca non allarga l'elenco alle altre origini.
  const typed = withFilter(list({}), { q: "log4j" }, "internal");
  assert.equal(sourceOf(typed, "internal"), "internal");
});

test("clearing the filters removes the text from the address and leaves the source alone", () => {
  const opened = list({ q: "APP-1", app: "a1", category: "secret", severity: "high", stage: "closed" });
  const cleared = withoutFilters(opened, sourceOf(opened, "internal"));
  assert.deepEqual(cleared, { view: "list", stage: "closed", source: "all" } satisfies VulnSearch);
  assert.equal(sourceOf(cleared, "internal"), "");
});

test("changing view keeps the shared filters and drops the stage and sort of the other one", () => {
  const s = list({ q: "log4j", app: "a1", severity: "high", stage: "closed", sort: "age", source: "internal" });
  assert.deepEqual(openView(s, "fixes", "FX-3"), {
    view: "fixes",
    q: "log4j",
    app: "a1",
    severity: "high",
    source: "internal",
    fx: "FX-3",
  });
  assert.deepEqual(openView(openView(s, "cve"), "cve", "CVE-2026-1").cve, "CVE-2026-1");
  assert.equal(openView(s, "list").stage, "closed");
});

test("the link of «To do» to the vulnerabilities nobody owns is read by the page of the actions only", () => {
  assert.deepEqual(validateVulnSearch({ unowned: true }), { unowned: true });
  assert.equal(list({ unowned: true } as VulnSearch).unowned, undefined);
});
