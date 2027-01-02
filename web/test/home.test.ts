import assert from "node:assert/strict";
import { test } from "node:test";
import type { Home } from "../src/api/homeApi.ts";
import * as h from "../src/lib/home.ts";
import { bySignal, nextMilestones, ownProjects } from "../src/lib/homeProjects.ts";
import type { ReleaseRow } from "../src/api/releasesApi.ts";
import { allPlanned, upcoming, withoutKey } from "../src/lib/homeReleases.ts";

const home = (views: Home["views"][number]["key"][], available: Home["available"] = []): Home => ({
  overview: null,
  views: views.map((key) => ({ key, tiles: null })),
  available,
});
const ids = (tiles: { id: string }[]) => tiles.map((t) => t.id);

test("the overview comes first only with more than one activity", () => {
  assert.deepEqual(h.tabsOf(home([])), []);
  assert.deepEqual(h.tabsOf(home(["projects"])), ["projects"]);
  assert.deepEqual(h.tabsOf(home(["projects", "security"])), ["overview", "projects", "security"]);
});

test("the ready overview shows only the activities of the person", () => {
  assert.deepEqual(ids(h.tilesOf(home(["requests", "security"]), "overview")), [
    "overview_numbers",
    "requests_phase",
    "security_first",
  ]);
});

test("tiles that no longer exist or cannot be read are not shown", () => {
  const x = h.setTiles(home(["projects"]), "projects", [
    { id: "projects_all", size: "half" },
    { id: "releases_next", size: "half" },
    { id: "gone", size: "half" },
    { id: h.chartTile("1"), size: "full" },
  ]);
  assert.deepEqual(ids(h.tilesOf(x, "projects")), ["projects_all", "chart:1"]);
});

test("a tile moves, widens, is added once and the view can go back", () => {
  const x = home(["projects"]);
  const ready = h.tilesOf(x, "projects");
  const moved = h.moveTile(ready, ready[2].id, 0);
  assert.equal(moved[0].id, ready[2].id);
  assert.equal(moved.length, ready.length);
  assert.equal(h.moveTile(ready, ready[0].id, -1), ready);
  assert.equal(h.resizeTile(ready, ready[1].id)[1].size, "full");
  assert.equal(h.addTile(ready, ready[0].id), ready);
  const custom = h.setTiles(x, "projects", moved);
  assert.ok(h.isCustom(custom, "projects"));
  assert.deepEqual(h.tilesOf(h.setTiles(custom, "projects", null), "projects"), ready);
});

test("a view removed can be added again", () => {
  const less = h.removeView(home(["requests", "projects"]), "projects");
  assert.deepEqual(h.tabsOf(less), ["requests"]);
  assert.deepEqual(less.available, ["projects"]);
  assert.deepEqual(h.tabsOf(h.addView(less, "projects")), ["overview", "requests", "projects"]);
});

test("the catalogue offers what is not there yet, also from views removed", () => {
  const x = home(["requests"], ["security"]);
  const c = h.catalogue(x, h.tilesOf(x, "requests"));
  assert.deepEqual(c.find((g) => g.view === "requests")?.ids, []);
  const two = home(["requests", "releases"]);
  assert.ok(h.catalogue(two, h.tilesOf(two, "requests"))[0].ids.includes("overview_numbers"));
  assert.ok(c.find((g) => g.view === "security")?.ids.includes("security_trend"));
  assert.equal(
    c.find((g) => g.view === "projects"),
    undefined,
  );
});

test("a saved chart says in which views it stands", () => {
  const x = home(["requests", "projects"]);
  const y = h.setTiles(x, "projects", h.addTile(h.tilesOf(x, "projects"), h.chartTile("7")));
  assert.deepEqual(h.placesOf(y, "7"), ["projects"]);
  assert.deepEqual(h.placesOf(y, "8"), []);
});

test("an unknown view in the address is ignored", () => {
  assert.deepEqual(h.validateHome({ view: "finance" }), {});
  assert.deepEqual(h.validateHome({ view: "overview" }), { view: "overview" });
});

const project = (key: string, over: object = {}) => ({
  key,
  title: key,
  mine: false,
  signal: "green" as const,
  end: null,
  milestones: [],
  ...over,
});

test("a project manager sees their own projects, anyone else all of them", () => {
  const all = [project("A"), project("B", { mine: true })];
  assert.deepEqual(
    ownProjects(all).items.map((p) => p.key),
    ["B"],
  );
  assert.equal(ownProjects([project("A")]).mine, false);
});

test("projects in trouble come first, then the ones that end sooner", () => {
  const list = [
    project("ok"),
    project("late", { signal: "red", end: "2027-03-01" }),
    project("soon", { signal: "red", end: "2027-01-01" }),
  ];
  assert.deepEqual(
    [...list].sort(bySignal).map((p) => p.key),
    ["soon", "late", "ok"],
  );
});

test("next milestones skip the reached, the past and the confidential ones", () => {
  const m = (id: string, date: string | null, over: object = {}) => ({
    id,
    title: id,
    date,
    state_category: "todo",
    restricted: false,
    ...over,
  });
  const p = project("A", {
    milestones: [
      m("later", "2027-02-01"),
      m("past", "2026-01-01"),
      m("done", "2027-01-05", { state_category: "done" }),
      m("secret", "2027-01-06", { restricted: true }),
      m("next", "2027-01-07"),
      m("none", null),
    ],
  }) as never;
  assert.deepEqual(
    nextMilestones([p], "2026-12-23").map((x) => x.id),
    ["next", "later"],
  );
});

test("planned releases past their date are kept apart", () => {
  const r = (version: string, planned_for: string | null) => ({
    application: "App",
    service: "s",
    version,
    planned_for,
  });
  const { next, late } = upcoming([r("3", null), r("2", "2027-01-10"), r("1", "2026-12-01")] as never[], "2026-12-23");
  assert.deepEqual(
    next.map((x: { version: string }) => x.version),
    ["2", "3"],
  );
  assert.deepEqual(
    late.map((x: { version: string }) => x.version),
    ["1"],
  );
});

test("an application name leaves out the key before it", () => {
  assert.equal(withoutKey("ARC-1 Dogana"), "Dogana");
  assert.equal(withoutKey("IAM / SSO"), "IAM / SSO");
});

test("planned releases are read to the last page, where the nearest ones are", async () => {
  const day = (i: number) =>
    `2027-${String(12 - Math.floor(i / 40)).padStart(2, "0")}-${String(28 - (i % 28)).padStart(2, "0")}`;
  const all = Array.from({ length: 430 }, (_, i) => ({ id: `r${i}`, planned_for: day(i) }) as ReleaseRow);
  const got = await allPlanned(async ({ limit = 50, offset = 0 }) => ({
    items: all.slice(offset, offset + limit),
    truncated: all.length > offset + limit,
  }));
  assert.equal(got.length, 430);
  assert.equal(got.at(-1)!.id, "r429");
});
