import { test } from "node:test";
import assert from "node:assert/strict";
import { simulate } from "../src/pages/governance/simulation.ts";
import type { Cabina, RankItem } from "../src/api/index.ts";
const a = { id: "a", key: "A-1" } as RankItem;
const b = { id: "b", key: "B-2" } as RankItem;
const fixture = () =>
  ({
    windows: {
      a: { start: "2026-03-02", end: "2026-03-06" },
      b: { start: "2026-03-09", end: "2026-03-13" },
    },
    dependencies: { b: ["a"] },
    release_dates: { b: "2026-03-17" },
    weeks: ["2026-03-02", "2026-03-09", "2026-03-16"],
    teams: [{ id: "t", name: "Team", capacity: [5, 5, 5], base: [0, 0, 4] }],
    rows: {
      a: { efforts: [{ team_id: "t", weeks: [4, 0, 0], days: 4 }] },
      b: { efforts: [{ team_id: "t", weeks: [0, 4, 0], days: 4 }] },
    },
  }) as unknown as Cabina;
test("lo slittamento raggiunge un successore, la sua scadenza e la capacità del team", () => {
  const cab = fixture();
  const result = simulate(cab, [a, b], a, 1);
  assert.equal(result.summary.dates[b.key], "2026-03-20");
  assert.equal(result.summary.overload, 3);
  assert.equal(result.summary.before, 0);
  assert.equal(result.conflicts.has("b"), true);
  assert.deepEqual(cab, fixture());
});
test("la simulazione segnala lavoro fuori orizzonte e dipendenze cicliche", () => {
  const cab = fixture();
  cab.dependencies = { a: ["b"], b: ["a"] };
  const x = simulate(cab, [a, b], a, 3);
  assert.ok(x.uncertain.size > 0);
  assert.equal(x.summary.outside, 8);
});
test("un anticipo incompatibile col predecessore resta esplicito", () => {
  const x = simulate(fixture(), [a, b], b, -1);
  assert.ok(x.conflicts.has("b"));
  assert.equal(x.summary.overload, 3);
});
