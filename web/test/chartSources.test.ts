import assert from "node:assert/strict";
import { test } from "node:test";
import type { Me } from "../src/api.ts";
import { readsChartSource, readsCosts } from "../src/lib/orgReach.ts";

const me = (permissions: string[], org_permissions?: string[]) =>
  ({ active_tenant: { permissions, org_permissions } }) as unknown as Me;

test("someone who reads one unit only is not offered releases and hours", () => {
  const unit = me(["element.read"], []);
  assert.equal(readsChartSource(unit, "projects"), true);
  assert.equal(readsChartSource(unit, "releases"), false);
  assert.equal(readsChartSource(unit, "hours"), false);
  assert.equal(readsChartSource(me(["element.read"], ["element.read"]), "hours"), true);
});

test("without reading anything only what the server narrows by itself is offered", () => {
  assert.equal(readsChartSource(me([]), "requests"), true);
  assert.equal(readsChartSource(me([]), "projects"), false);
});

test("costs need the permission on the whole organization", () => {
  assert.equal(readsCosts(me(["finance.read"], [])), false);
  assert.equal(readsCosts(me(["*"], ["*"])), true);
});
