// Le regole di lettura della mappa (src/lib/reach.ts): motivi, applicazioni contate una volta, che cosa si può fermare.
import { test } from "node:test";
import assert from "node:assert/strict";
import type { ReachApp, ReachBranch, ReachMap, ReachNode, ReachProblem } from "../src/api/reachApi.ts";
import {
  emptyMessage,
  everyApp,
  leadsTo,
  priorityRank,
  reasons,
  stoppable,
  toReachFilter,
  validateReach,
} from "../src/lib/reach.ts";

const app = (id: string, x: Partial<ReachApp> = {}) =>
  ({ application: { id, title: id }, why: [], problems: [], ...x }) as unknown as ReachApp;
const node = (id: string, reached: ReachNode[] = []) => ({ ...app(id), reached }) as ReachNode;
const branch = (id: string, reached: ReachNode[]) => ({ ...node(id, reached), frees: 0, total: 0 }) as ReachBranch;

test("i motivi: al più tre, prima quelli che rendono urgente", () => {
  assert.deepEqual(reasons({ why: ["important", "data", "reached", "kev"] }), ["kev", "reached", "data"]);
  assert.deepEqual(reasons({ why: ["internal"] }), ["internal"]);
});

test("un'applicazione raggiunta da più ingressi si conta una volta, e vince quando è un ingresso", () => {
  const inner = branch("b", []);
  const m = {
    branches: [branch("a", [node("b", [node("c")])]), inner],
    others: [app("d")],
    crossed: [app("c")],
    healthy: [],
  } as unknown as ReachMap;
  assert.deepEqual(
    everyApp(m)
      .map((x) => x.application.id)
      .sort(),
    ["a", "b", "c", "d"],
  );
  assert.equal(
    everyApp(m).find((x) => x.application.id === "b"),
    inner,
  );
  assert.deepEqual(leadsTo(m.branches[0]), ["b", "c"]);
  assert.deepEqual(leadsTo(m.others[0]), []);
});

test("una protezione ferma solo ciò che è aperto a Internet e non è già usato in attacchi", () => {
  const p = (cve: string, x: Partial<ReachProblem>) =>
    ({ cve, open: true, shielded: false, kev: false, ...x }) as ReachProblem;
  const a = app("a", {
    problems: [p("si", {}), p("interno", { open: false }), p("fermato", { shielded: true }), p("usato", { kev: true })],
  });
  assert.deepEqual(
    stoppable(a).map((x) => x.cve),
    ["si"],
  );
});

test("l'indirizzo della pagina: viste note, filtri, e l'ordine delle priorità", () => {
  assert.deepEqual(validateReach({ view: "altro", all: "1", platform: "OpenShift" }), {
    view: undefined,
    area: undefined,
    supplier: undefined,
    all: true,
    platform: "OpenShift",
  });
  assert.equal(toReachFilter({ all: true }).scope, "all");
  assert.ok(priorityRank("now") < priorityRank("soon") && priorityRank("planned") < priorityRank(""));
});

test("senza ingressi noti: se di qualcuna non si sa, la pagina non rassicura", () => {
  const map = (unknown: number, x: Partial<ReachMap> = {}) =>
    ({ branches: [], others: [], crossed: [], healthy: [], counts: { unknown }, ...x }) as unknown as ReachMap;
  assert.equal(emptyMessage(map(6, { others: [app("a")] })), "reach.m.noneUnknown");
  assert.equal(emptyMessage(map(2)), "reach.m.noneUnknown");
  assert.equal(emptyMessage(map(0, { others: [app("a")] })), "reach.m.none");
  assert.equal(emptyMessage(map(0)), "reach.m.nothing");
  assert.equal(emptyMessage(map(3, { branches: [branch("a", [])] })), null);
});
