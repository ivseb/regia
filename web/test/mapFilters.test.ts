import assert from "node:assert/strict";
import { test } from "node:test";
import type { GraphNode } from "../src/api/eaApi";
import { findNode, isShown, showing, teamsOnMap, type NetworkFilters } from "../src/pages/ea/mapFilters.ts";

const node = (id: string, more: Partial<GraphNode> = {}) =>
  ({ id, key: `ARC-${id}`, name: `App ${id}`, type: "application", state_category: "", ...more }) as GraphNode;
const claims = node("1", { team_id: "t1", criticality: "critical", dora: true });
const site = node("2", { team_id: "t2", criticality: "low", code: "SITE" });
const asset = node("3", { type: "logical_asset", name: "Canali" });
const all: NetworkFilters = { types: new Set(["application", "logical_asset"]), team: "", minCrit: 0, doraOnly: false };

test("filters about applications leave the other nodes alone", () => {
  const f = { ...all, team: "t1", minCrit: 4, doraOnly: true };
  assert.deepEqual(
    [claims, site, asset].filter((n) => isShown(n, f)),
    [claims, asset],
  );
});

test("what one looks for shows up: only the filters that hide it go away", () => {
  const narrow: NetworkFilters = { types: new Set(["logical_asset"]), team: "t1", minCrit: 1, doraOnly: true };
  const f = showing(site, narrow);
  assert.ok(isShown(site, f));
  assert.deepEqual([f.team, f.minCrit, f.doraOnly], ["", 1, false]);
  const same = showing(claims, { ...all, team: "t1" });
  assert.equal(same.team, "t1");
  assert.ok(isShown(asset, showing(asset, { ...all, types: new Set() })));
});

test("search finds by exact code first, then by a piece of the name, and says nothing otherwise", () => {
  const nodes = [node("9", { name: "site map" }), site, asset];
  assert.equal(findNode(nodes, " site ")?.id, "2");
  assert.equal(findNode(nodes, "cana")?.id, "3");
  assert.equal(findNode(nodes, "nothing like this"), undefined);
  assert.equal(findNode(nodes, "  "), undefined);
});

test("the team menu offers only teams with an application on the map", () => {
  const graph = {
    nodes: [claims, { ...site, state_category: "done" }, { ...asset, team_id: "t3" }],
    teams: ["t1", "t2", "t3", "t4"].map((key) => ({ key, name: key })),
  };
  const keys = (l: { key: string }[]) => l.map((x) => x.key);
  assert.deepEqual(keys(teamsOnMap(graph)), ["t1", "t2"]);
  assert.deepEqual(keys(teamsOnMap(graph, (n) => n.state_category !== "done")), ["t1"]);
});
