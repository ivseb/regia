import assert from "node:assert/strict";
import { test } from "node:test";
import {
  andamento,
  filtra,
  gruppi,
  perChange,
  perGravita,
  byInterval,
  weeklyCompliance,
  somma,
  ceiling,
  type Arrival,
  type InstallationToday,
} from "../src/lib/dashboard.ts";

const x = (o: Partial<InstallationToday> & { c?: number; h?: number; mai?: boolean }): InstallationToday =>
  ({
    service_id: o.service ?? "s",
    service: "s",
    application_ref: "A-1",
    application: "App",
    origin: "internal",
    team_id: null,
    team: null,
    assets: [],
    environment: "prod",
    production: true,
    version: "1",
    checks: "none",
    today: o.mai ? null : { critical: o.c ?? 0, high: o.h ?? 0 },
    old_scan: false,
    stale: false,
    series: [null, [1, 2]],
    week: { known: false, critical: 0, high: 0, blocking: false, stale: false },
    ...o,
  }) as InstallationToday;

test("senza ambiente vale la produzione; un filtro si può ignorare", () => {
  const items = [
    x({ service: "a", c: 1 }),
    x({ service: "b", environment: "collaudo", production: false, team_id: "t1" }),
  ];
  assert.deepEqual(
    filtra(items, {}).map((i) => i.service),
    ["a"],
  );
  assert.equal(filtra(items, { env: "tutti" }).length, 2);
  assert.deepEqual(
    filtra(items, { env: "collaudo", area: "t1" }).map((i) => i.service),
    ["b"],
  );
  assert.deepEqual(
    filtra(items, { env: "tutti", area: "nessuna" }).map((i) => i.service),
    ["a"],
  );
  assert.equal(filtra(items, { env: "tutti", only: "critical" }).length, 1);
  assert.equal(filtra(items, { env: "tutti", only: "critical" }, ["only"]).length, 2);
});

test("mai analizzata non è zero", () => {
  const items = [x({ service: "a", c: 2, h: 3 }), x({ service: "b", mai: true, series: [null, null] })];
  assert.deepEqual(somma(items), { critical: 2, high: 3, n: 2, analyzed: 1 });
  assert.deepEqual(andamento(items, 2), [null, { critical: 1, high: 2, analyzed: 1 }]);
  assert.equal(filtra(items, { only: "analysis" })[0].service, "b");
  assert.deepEqual(
    [x({ service: "pulita" }), x({ service: "ignota", mai: true }), x({ service: "grave", c: 1 })]
      .sort(perGravita)
      .map((i) => i.service),
    ["grave", "ignota", "pulita"],
  );
});

test("la settimana si confronta solo su ciò che era già analizzato", () => {
  const week = { known: true, critical: 5, high: 0, blocking: false, stale: false };
  assert.deepEqual(weeklyCompliance([x({ c: 3, week }), x({ service: "nuovo", c: 100 })], "critical"), {
    diff: -2,
    su: 1,
  });
  assert.equal(weeklyCompliance([x({ c: 3 })], "critical"), null);
});

test("gruppi, change e intervalli", () => {
  const assets = [
    { ref: "AS-1", title: "Negozio" },
    { ref: "AS-2", title: "Cassa" },
  ];
  const g = gruppi(
    [x({ c: 1, assets: ["AS-1", "AS-2"] }), x({ service: "b", c: 4, assets: ["AS-2"] }), x({ service: "c" })],
    "asset",
    assets,
    "Nessuno",
  );
  assert.deepEqual(
    g.map((r) => [r.title, r.items.length]),
    [
      ["Cassa", 2],
      ["Negozio", 1],
      ["Nessuno", 1],
    ],
  );
  const r = (service_id: string, change: string, at: string) =>
    ({
      service_id,
      change,
      change_title: "",
      at,
      release_id: service_id + at,
      environment: "prod",
      version: "1",
    }) as Arrival;
  const arrivals = [
    r("a", "CHG-1", "2026-01-03T00:00:00Z"),
    r("b", "CHG-1", "2026-01-02T12:00:00Z"),
    r("c", "", "2026-01-02T00:00:00Z"),
  ];
  assert.deepEqual(
    perChange(arrivals).map((u) => u.items.length),
    [2, 1],
  );
  assert.deepEqual(
    byInterval(arrivals, ["2026-01-01T00:00:00Z", "2026-01-02T00:00:00Z", "2026-01-03T00:00:00Z"]),
    [0, 1, 2],
  );
});

test("l'asse si ferma su un numero facile", () => {
  assert.deepEqual([0, 3, 7, 12, 38, 147, 1611].map(ceiling), [4, 4, 10, 20, 40, 200, 2000]);
});
