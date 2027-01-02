// L'elenco delle applicazioni: che cosa conta ogni filtro, la ricerca e i gruppi.
import assert from "node:assert/strict";
import { test } from "node:test";
import type { EdgeType, GraphNode, LandscapeApp } from "../src/api/eaApi.ts";
import { adjacency } from "../src/pages/ea/graphModel.ts";
import {
  filterRows,
  graphRows,
  groupRows,
  groupsInPage,
  orderRows,
  searchRows,
  type CatalogRow,
  type RowFilter,
} from "../src/pages/ea/catalogModel.ts";

const TODAY = "2026-12-26";
const node = (id: string, more: Partial<GraphNode> = {}): GraphNode => ({
  id,
  key: id,
  name: id,
  type: "application",
  type_name: "",
  state: "",
  state_category: "in_progress",
  ...more,
});
const about = (id: string, more: Partial<LandscapeApp> = {}): LandscapeApp => ({
  id,
  summary: "",
  data_classification: "",
  origin: "internal",
  joined: false,
  team_lead: "",
  exposure: "",
  technologies: [],
  owners: [],
  ...more,
});
const tech = (name: string, ends = "") => ({ name, version: "", category: "", ends });
const types = ["calls", "composed_of"].map((key): EdgeType => ({
  key,
  outward_name: key,
  inward_name: key,
  category: key === "calls" ? "dependency" : "composition",
  impact_direction: "forward",
}));
const edge = (source: string, target: string, type = "calls") => ({ id: source + target + type, type, source, target });

function catalog(): CatalogRow[] {
  const edges = [
    edge("portal", "claims"),
    edge("app", "claims"),
    edge("claims", "archive"),
    edge("Claims asset", "claims", "composed_of"),
    edge("Claims asset", "archive", "composed_of"),
    edge("Channels", "archive", "composed_of"),
  ];
  const nodes = [
    node("claims", { criticality: "critical", team: "Claims team" }),
    node("portal", { criticality: "high", time: "migrate" }),
    node("app", { criticality: "high" }),
    node("archive"),
    node("old", { state_category: "done", criticality: "critical" }),
    node("hidden"),
    node("Claims asset", { type: "logical_asset" }),
    node("Channels", { type: "logical_asset" }),
  ];
  const info = [
    about("claims", {
      summary: "Opens and closes claims",
      data_classification: "personal, financial",
      technologies: [tech("Java", "2025-11-30")],
    }),
    about("portal", { exposure: "internet", technologies: [tech("React", "2027-01-01")] }),
    about("app", { owners: [{ role: "Owner", name: "Fabio" }], data_classification: "company_only" }),
    about("archive"),
    about("old"),
  ];
  return graphRows(
    { nodes, edges, edge_types: types, node_types: [], teams: [] },
    new Map(info.map((i) => [i.id, i])),
    adjacency(edges, types),
  );
}
const ids = (rows: CatalogRow[]) => rows.map((r) => r.node.id).sort();

test("each filter answers its question and leaves out what is no longer in use", () => {
  const rows = catalog();
  const by = (f: RowFilter | "") => ids(filterRows(rows, f, TODAY));
  assert.deepEqual(by(""), ["app", "archive", "claims", "hidden", "portal"]);
  assert.deepEqual(by("critical"), ["claims"], "quella dismessa non conta tra le critiche");
  assert.deepEqual(by("retired"), ["old"]);
  assert.deepEqual(by("internet"), ["portal"]);
  assert.deepEqual(by("personal"), ["claims"]);
  assert.deepEqual(by("ended"), ["claims"]);
  assert.deepEqual(by("leaving"), ["portal"]);
  assert.deepEqual(by("unanswered"), ["archive", "portal"], "di chi non si può aprire non si dice che manca qualcuno");
});

test("only applications count as someone to talk to", () => {
  const rows = new Map(catalog().map((r) => [r.node.id, r]));
  assert.equal(rows.get("claims")?.talks, 3);
  assert.equal(rows.get("claims")?.usedBy, 2);
  assert.equal(rows.get("archive")?.talks, 1, "gli asset che la comprendono non sono interlocutori");
});

test("search looks at name, purpose, people, assets and technologies, all words together", () => {
  const rows = catalog();
  assert.deepEqual(ids(searchRows(rows, "java")), ["claims"]);
  assert.deepEqual(ids(searchRows(rows, "fabio")), ["app"]);
  assert.deepEqual(ids(searchRows(rows, "channels")), ["archive"]);
  assert.deepEqual(ids(searchRows(rows, "opens java")), ["claims"]);
  assert.deepEqual(ids(searchRows(rows, "opens react")), []);
});

test("a shared application is in every asset group; the ones without a group come last", () => {
  const groups = groupRows(filterRows(catalog(), "", TODAY), "asset", "None");
  assert.deepEqual(
    groups.map((g) => [g.name, ids(g.rows)]),
    [
      ["Channels", ["archive"]],
      ["Claims asset", ["archive", "claims"]],
      ["None", ["app", "hidden", "portal"]],
    ],
  );
});

test("a group split between two pages keeps its own total", () => {
  const groups = groupRows(filterRows(catalog(), "", TODAY), "asset", "None");
  const page = (start: number) => groupsInPage(groups, start, 4).map((g) => [g.name, ids(g.rows), g.total]);
  assert.deepEqual(page(0), [
    ["Channels", ["archive"], 1],
    ["Claims asset", ["archive", "claims"], 2],
    ["None", ["portal"], 3],
  ]);
  assert.deepEqual(page(4), [["None", ["app", "hidden"], 3]]);
});

test("the most important come first, then the most used on request", () => {
  const rows = filterRows(catalog(), "", TODAY);
  assert.deepEqual(
    orderRows(rows, "importance").map((r) => r.node.id),
    ["claims", "app", "portal", "archive", "hidden"],
  );
  assert.equal(orderRows(rows, "used")[1].node.id, "archive");
});
