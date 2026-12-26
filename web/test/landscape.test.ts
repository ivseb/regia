// La mappa a riquadri: dove finisce ogni applicazione, e che i riquadri non si coprano.
import assert from "node:assert/strict";
import { test } from "node:test";
import type { EdgeType, GraphEdge, GraphNode, LandscapeApp } from "../src/api/eaApi.ts";
import { adjacency } from "../src/pages/ea/graphModel.ts";
import {
  CARD_H,
  CARD_W,
  SHARED,
  UNGROUPED,
  affected,
  cardPositions,
  externalBox,
  externalId,
  groupBoxes,
  link,
  mapLinks,
  placeBoxes,
  whoAnswers,
  wrapName,
} from "../src/pages/ea/landscapeModel.ts";

const node = (id: string, type = "application"): GraphNode => ({
  id,
  key: id,
  name: id,
  type,
  type_name: type,
  state: "",
  state_category: "",
});
const edge = (source: string, target: string, type = "composed_of"): GraphEdge => ({
  id: `${source}-${target}-${type}`,
  type,
  source,
  target,
});
const names = { shared: "In comune", ungrouped: "Senza asset", ungroupedOf: (team: string) => `${team} · senza asset` };
const homes = (nodes: GraphNode[], edges: GraphEdge[]) =>
  new Map(groupBoxes({ nodes, edges }, () => true, names).flatMap((b) => b.apps.map((a) => [a.id, b.id])));

test("an application sits in its asset, among the shared ones or without an asset", () => {
  const h = homes(
    [node("A", "logical_asset"), node("B", "logical_asset"), node("one"), node("both"), node("used"), node("none")],
    [edge("A", "one"), edge("B", "one", "uses"), edge("A", "both"), edge("B", "both"), edge("B", "used", "uses")],
  );
  assert.equal(h.get("one"), "A", "chi la usa soltanto non la porta fuori dal suo asset");
  assert.equal(h.get("both"), SHARED);
  assert.equal(h.get("used"), "B");
  assert.equal(h.get("none"), UNGROUPED);
});

test("dependencies between applications do not count as membership", () => {
  const h = homes([node("A", "logical_asset"), node("x"), node("y")], [edge("x", "y", "uses"), edge("A", "y")]);
  assert.equal(h.get("x"), UNGROUPED);
  assert.equal(h.get("y"), "A");
});

test("no application is lost and empty assets stay visible unless filtered", () => {
  const nodes = [node("A", "logical_asset"), node("empty", "logical_asset"), node("x"), node("y")];
  const g = { nodes, edges: [edge("A", "x")] };
  const all = groupBoxes(g, () => true, names);
  assert.equal(all.flatMap((b) => b.apps).length, 2);
  assert.ok(all.some((b) => b.id === "empty"));
  assert.ok(!groupBoxes(g, (n) => n.id === "x", names, false).some((b) => b.id === "empty"));
});

test("many applications without an asset split by team, and none is lost", () => {
  const some = (n: number) =>
    Array.from({ length: n }, (_, i) => ({
      ...node(`a${i}`),
      ...(i % 3 ? { team_id: `t${i % 3}`, team: `Team ${i % 3}` } : {}),
    }));
  const few = groupBoxes({ nodes: some(30), edges: [] }, () => true, names);
  assert.deepEqual(
    few.map((b) => b.id),
    [UNGROUPED],
  );
  const many = groupBoxes({ nodes: some(90), edges: [] }, () => true, names);
  assert.deepEqual(
    many.map((b) => [b.name, b.apps.length]),
    [
      ["Senza asset", 30],
      ["Team 1 · senza asset", 30],
      ["Team 2 · senza asset", 30],
    ],
  );
  assert.equal(new Set(many.map((b) => b.id)).size, 3, "ogni riquadro ha il suo identificativo");
});

test("boxes and cards never overlap, even in a large catalogue", () => {
  const nodes: GraphNode[] = [];
  const edges: GraphEdge[] = [];
  for (let a = 0; a < 40; a++) {
    nodes.push(node(`asset${a}`, "logical_asset"));
    for (let i = 0; i < 1 + ((a * 7) % 19); i++) {
      nodes.push(node(`app${a}-${i}`));
      edges.push(edge(`asset${a}`, `app${a}-${i}`));
      if (i === 0) edges.push(edge(`asset${(a + 1) % 40}`, `app${a}-${i}`));
    }
  }
  const boxes = placeBoxes(groupBoxes({ nodes, edges }, () => true, names));
  const apart = (a: { x: number; y: number; w: number; h: number }, b: typeof a) =>
    a.x + a.w <= b.x || b.x + b.w <= a.x || a.y + a.h <= b.y || b.y + b.h <= a.y;
  boxes.forEach((a, i) => boxes.slice(i + 1).forEach((b) => assert.ok(apart(a, b), `${a.id} copre ${b.id}`)));
  const cards = cardPositions(boxes);
  assert.equal(cards.size, nodes.filter((n) => n.type === "application").length);
  for (const b of boxes)
    for (const a of b.apps) {
      const p = cards.get(a.id)!;
      assert.ok(p.x >= b.x && p.y >= b.y && p.x + CARD_W <= b.x + b.w && p.y + CARD_H <= b.y + b.h);
    }
  const w = Math.max(...boxes.map((b) => b.x + b.w));
  const h = Math.max(...boxes.map((b) => b.y + b.h));
  assert.ok(w / h > 0.6 && w / h < 4, `proporzioni ${w}×${h}`);
});

test("a single application and an empty catalogue are drawn too", () => {
  assert.equal(placeBoxes(groupBoxes({ nodes: [node("x")], edges: [] }, () => true, names)).length, 1);
  assert.deepEqual(placeBoxes([]), []);
});

test("arrows start and end on the facing side", () => {
  assert.match(link({ x: 0, y: 0 }, { x: 500, y: 0 }), new RegExp(`^M${CARD_W},35C.* 500,35$`));
  assert.match(link({ x: 500, y: 0 }, { x: 0, y: 0 }), new RegExp(`^M500,35C.* ${CARD_W},35$`));
});

test("long names take two lines at most", () => {
  assert.deepEqual(wrapName("Gestore sinistri"), ["Gestore sinistri"]);
  const long = wrapName("Sistema centrale per la gestione documentale delle pratiche");
  assert.equal(long.length, 2);
  assert.ok(long.every((l) => l.length <= 24));
});

const calls: EdgeType = {
  key: "calls_api",
  outward_name: "chiama",
  inward_name: "è chiamata da",
  category: "dependency",
  impact_direction: "forward",
};
const reads: EdgeType = { ...calls, key: "reads_data" };
const part: EdgeType = { ...calls, key: "composed_of", category: "composition" };
const mail = { id: "mail", name: "Posta", applications: ["web", "hidden"] };

test("one arrow per pair, only for dependencies and only between what is on screen", () => {
  const edges = [
    edge("web", "core", "calls_api"),
    edge("web", "core", "reads_data"),
    edge("asset", "web", "composed_of"),
    edge("web", "hidden", "calls_api"),
  ];
  const links = mapLinks(
    { edges, edge_types: [calls, reads, part] },
    [mail],
    new Set(["web", "core", externalId("mail")]),
  );
  assert.deepEqual(links, [
    { source: "web", target: "core", external: false },
    { source: "web", target: externalId("mail"), external: true },
  ]);
});

test("external services are shown only when something on screen uses them", () => {
  assert.equal(externalBox([mail], new Set(["core"]), "Esterni"), null);
  assert.deepEqual(
    externalBox([mail], new Set(["web"]), "Esterni")?.apps.map((a) => a.name),
    ["Posta"],
  );
});

test("who suffers from a stop: dependents by distance, starting from users of an external service", () => {
  const adj = adjacency([edge("web", "core", "calls_api"), edge("app", "web", "calls_api")], [calls]);
  assert.deepEqual(
    [...affected(adj, ["core"], [mail])],
    [
      ["core", 0],
      ["web", 1],
      ["app", 2],
    ],
  );
  const ext = affected(adj, [externalId("mail")], [mail]);
  assert.equal(ext.get("web"), 1);
  assert.equal(ext.get("app"), 2);
});

test("who answers: a person first, then who leads the team, then the team", () => {
  const about = (owners: LandscapeApp["owners"], team_lead: string) => ({ owners, team_lead }) as LandscapeApp;
  const n = { ...node("web"), team: "Web" };
  assert.equal(whoAnswers(n, about([{ role: "Responsabile", name: "Ada" }], "Bea")), "Ada");
  assert.equal(whoAnswers(n, about([], "Bea")), "Bea");
  assert.equal(whoAnswers(n, undefined), "Web");
  assert.equal(whoAnswers(node("web"), about([], "")), "");
});
