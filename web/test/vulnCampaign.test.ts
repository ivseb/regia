// Campagne con ricette e Renovate governato (src/pages/vulnerabilities/vulnCampaign.ts): strade, stati dei bersagli,
// percentuale, scadenze, ordine degli aggiornamenti e controllo della politica. `pnpm test` (node:test).
import { test } from "node:test";
import assert from "node:assert/strict";
import {
  CHIUSI,
  STATI,
  updatesOf,
  applicationUpdates,
  countStatuses,
  toWatch,
  daysToDeadline,
  jsonLeggibile,
  sortUpdates,
  sortTargets,
  percentuale,
  routeWeight,
  policyProblems,
  dataOraLocale,
  worstRoute,
} from "../src/pages/vulnerabilities/vulnCampaign.ts";

test("le strade vanno dalla più leggera alla più invasiva, come nel server", () => {
  assert.ok(routeWeight("lockfile") < routeWeight("direct"));
  assert.ok(routeWeight("direct") < routeWeight("parent"));
  assert.ok(routeWeight("major") < routeWeight("override"));
  assert.equal(routeWeight(""), -1);
  assert.equal(routeWeight(null), -1);
  assert.equal(routeWeight("boh"), -1);
});

test("strada peggiore della ricetta: solo se più invasiva, e solo se entrambe note", () => {
  assert.equal(worstRoute("direct", "override"), true);
  assert.equal(worstRoute("parent", "lockfile"), false);
  assert.equal(worstRoute("direct", "direct"), false);
  assert.equal(worstRoute("", "override"), false);
  assert.equal(worstRoute("direct", ""), false);
});

test("conteggio degli stati: tutti presenti, anche a zero; gli sconosciuti non contano", () => {
  const c = countStatuses([{ state: "todo" }, { state: "todo" }, { state: "released" }, { state: "boh" }]);
  assert.equal(c.todo, 2);
  assert.equal(c.released, 1);
  assert.equal(c.late, 0);
  assert.deepEqual(Object.keys(c), [...STATI]);
  assert.deepEqual(CHIUSI, ["released", "not_affected", "exception"]);
});

test("percentuale per difetto, limitata fra 0 e 100", () => {
  assert.equal(percentuale(2, 3), 66);
  assert.equal(percentuale(2, 5), 40);
  assert.equal(percentuale(0, 0), 0);
  assert.equal(percentuale(5, 5), 100);
  assert.equal(percentuale(7, 5), 100);
  assert.equal(percentuale(Number.NaN, 5), 0);
});

test("bersagli: prima quelli in ritardo e da fare, poi per nome", () => {
  const xs = sortTargets([
    { state: "released", service: "a" },
    { state: "todo", service: "z" },
    { state: "late", service: "m" },
    { state: "todo", service: "b" },
    { state: "boh", service: "c" },
  ]);
  assert.deepEqual(
    xs.map((x) => `${x.state}:${x.service}`),
    ["late:m", "todo:b", "todo:z", "released:a", "boh:c"],
  );
});

test("giorni alla scadenza: oggi è 0, ieri -1, senza data null", () => {
  const now = Date.parse("2026-12-04T10:00:00Z");
  assert.equal(daysToDeadline("2026-12-04T20:00:00Z", now), 0);
  assert.equal(daysToDeadline("2026-12-06T11:00:00Z", now), 2);
  assert.equal(daysToDeadline("2026-12-04T09:00:00Z", now), -1);
  assert.equal(daysToDeadline("2026-12-02T09:00:00Z", now), -3);
  assert.equal(daysToDeadline(null, now), null);
  assert.equal(daysToDeadline("non è una data", now), null);
});

test("la data della campagna conserva ora e minuti sia in inverno sia in estate", () => {
  for (const iso of ["2026-12-04T10:14:00Z", "2026-06-01T22:59:00Z"]) {
    assert.equal(new Date(dataOraLocale(iso)).getTime(), Date.parse(iso));
  }
});

test("aggiornamenti: prima quelli bloccati, poi gli override, poi i più vecchi", () => {
  const xs = sortUpdates([
    { ref: "1", risk: "ok", opened_at: "2026-11-01T00:00:00Z" },
    { ref: "2", risk: "override", opened_at: "2026-12-01T00:00:00Z" },
    { ref: "3", risk: "locked", opened_at: "2026-12-02T00:00:00Z" },
    { ref: "4", risk: "ok", opened_at: "2026-10-01T00:00:00Z" },
  ]);
  assert.deepEqual(
    xs.map((x) => x.ref),
    ["3", "2", "4", "1"],
  );
  assert.equal(toWatch(xs), 2);
});

test("aggiornamenti: le applicazioni per nome, quelle senza applicazione in fondo, e il filtro", () => {
  const xs = [
    { ref: "1", application_key: "APP-2", application: "Ordini", risk: "ok" },
    { ref: "2", application_key: null, application: null, risk: "locked" },
    { ref: "3", application_key: "APP-1", application: "Magazzino", risk: "override" },
    { ref: "4", application_key: "APP-2", application: "Ordini", risk: "locked" },
  ];
  assert.deepEqual(applicationUpdates(xs), [
    { key: "APP-1", name: "Magazzino", count: 1, risky: 1 },
    { key: "APP-2", name: "Ordini", count: 2, risky: 1 },
    { key: "", name: "", count: 1, risky: 1 },
  ]);
  assert.deepEqual(
    updatesOf(xs, "").map((x) => x.ref),
    ["1", "2", "3", "4"],
  );
  assert.deepEqual(
    updatesOf(xs, "APP-2").map((x) => x.ref),
    ["1", "4"],
  );
  assert.deepEqual(
    updatesOf(xs, "-").map((x) => x.ref),
    ["2"],
  );
});

test("politica di Renovate: criticità mancanti, giorni fuori scala, unione da sé sulle critiche", () => {
  const crits = ["low", "medium", "high", "critical"];
  const ok = {
    low: { min_release_age_days: 3, automerge: "patch" },
    medium: { min_release_age_days: 7, automerge: "patch" },
    high: { min_release_age_days: 14, automerge: "none" },
    critical: { min_release_age_days: 14, automerge: "none" },
  };
  assert.deepEqual(policyProblems(ok, crits, 90), []);
  assert.deepEqual(policyProblems({ ...ok, critical: undefined as never }, crits, 90), ["renovate_classes"]);
  assert.deepEqual(policyProblems({ ...ok, low: { min_release_age_days: 120, automerge: "patch" } }, crits, 90), [
    "renovate_days",
  ]);
  assert.deepEqual(policyProblems({ ...ok, medium: { min_release_age_days: 1.5, automerge: "patch" } }, crits, 90), [
    "renovate_days",
  ]);
  assert.deepEqual(policyProblems({ ...ok, critical: { min_release_age_days: 14, automerge: "patch" } }, crits, 90), [
    "renovate_automerge_critical",
  ]);
  assert.deepEqual(policyProblems(null, crits, 90), ["renovate_classes"]);
});

test("JSON leggibile: rientra il JSON, lascia il resto com'è", () => {
  assert.equal(jsonLeggibile('{"a":1}'), '{\n  "a": 1\n}');
  assert.equal(jsonLeggibile("non json"), "non json");
  assert.equal(jsonLeggibile(""), "");
  assert.equal(jsonLeggibile(null), "");
});
