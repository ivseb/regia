// Le regole di lettura di «Pipeline» (src/lib/pipelines.ts): filtri, conteggi e gruppi.
import { test } from "node:test";
import assert from "node:assert/strict";
import type { Line } from "../src/api/pipelinesApi.ts";
import type { Ramo } from "../src/api/panelsApi.ts";
import { byBranchTurn, byState, linesWaiting, linesWithin, validatePipelines, waits } from "../src/lib/pipelines.ts";

const line = (title: string, x: Partial<Line> = {}, area = "A"): Line =>
  ({
    id: title,
    title,
    application: { key: title, area, area_id: area, team: "", lead: "Rossi", assets: [{ title: "Vendite" }] },
    state: "calm",
    broken: [],
    review: 0,
    fix: 0,
    waiting: [],
    ...x,
  }) as unknown as Line;

const items = [
  line("Broken", { state: "broken", broken: [{ service: "api" }] as Line["broken"], fix: 2 }),
  line("Review", { state: "review", review: 3, fix: 1 }, "B"),
  line("Calm"),
  line("Loose", { application: null }),
];

test("si cerca per applicazione, asset, responsabile e parte; l'area restringe", () => {
  assert.deepEqual(
    linesWithin(items, { q: "vendite" }).map((l) => l.title),
    ["Broken", "Review", "Calm"],
  );
  assert.deepEqual(
    linesWithin(items, { q: "api" }).map((l) => l.title),
    ["Broken"],
  );
  assert.deepEqual(
    linesWithin(items, { area: "B" }).map((l) => l.title),
    ["Review"],
  );
});

test("il conteggio delle modifiche da sistemare comprende quelle di chi si ferma per altro", () => {
  assert.equal(
    items.reduce((n, l) => n + waits(l, "fix"), 0),
    3,
  );
  assert.deepEqual(
    linesWaiting(items, "fix").map((l) => l.title),
    ["Broken", "Review"],
  );
  assert.equal(waits(items[0], "broken"), 1);
});

test("i gruppi vuoti non si mostrano e tengono l'ordine di chi aspetta", () => {
  assert.deepEqual(
    byState(items).map((g) => g.state),
    ["broken", "review", "calm"],
  );
  const branches = ["going", "", "fix", "broken"].map((turn) => ({ turn }) as Ramo);
  assert.deepEqual(
    byBranchTurn(branches).map((g) => g.turn),
    ["broken", "fix", "", "going"],
  );
});

test("dall'indirizzo si leggono solo i filtri che esistono", () => {
  assert.deepEqual(validatePipelines({ wait: "x", mine: "1", q: "a" }), {
    q: "a",
    area: undefined,
    wait: undefined,
    mine: true,
  });
});
