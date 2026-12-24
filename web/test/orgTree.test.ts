import assert from "node:assert/strict";
import { test } from "node:test";
import type { OrgUnitNode } from "../src/api";
import {
  ancestorIds,
  countBelow,
  layoutOf,
  matching,
  missingLead,
  subtreeIds,
} from "../src/pages/organization/orgTree.ts";
import { NO_GROUP, dutiesByMember, matchesFilter, sourcesOf } from "../src/pages/admin/peopleModel.ts";
import type { AdminMember } from "../src/api/adminApi";
import type { DutyCoverage } from "../src/lib/whoDoesWhat";

const unit = (id: string, kind: string, parent_id: string | null, more = {}) =>
  ({ id, name: id, kind, parent_id, manager_id: null, archived: false, ...more }) as unknown as OrgUnitNode;
const items = [
  unit("company", "company", null),
  unit("sales", "division", "company", { manager_id: "m1" }),
  unit("web", "department", "sales"),
  unit("alone", "department", null),
];

test("layout puts the company on top and keeps units without a company apart", () => {
  const l = layoutOf(items);
  assert.deepEqual(
    l.companies.map((b) => b.unit.id),
    ["company"],
  );
  assert.deepEqual(
    l.loose.map((b) => b.unit.id),
    ["alone"],
  );
  assert.equal(countBelow(l.companies[0]), 2);
});

test("a branch knows what is below and above it", () => {
  assert.deepEqual([...subtreeIds(items, "sales")].sort(), ["sales", "web"]);
  assert.deepEqual([...ancestorIds(items, ["web"])].sort(), ["company", "sales"]);
});

test("search finds a unit by name and missing leads are counted once", () => {
  assert.deepEqual(
    matching(items, "WEB").map((u) => u.id),
    ["web"],
  );
  assert.deepEqual(
    items.filter(missingLead).map((u) => u.id),
    ["company", "web", "alone"],
  );
});

const person = (more: object) =>
  ({ id: "a", status: "active", units: [], groups: [], roles: [], ...more }) as unknown as AdminMember;
const none = { status: "", units: null, group: "", system: new Set(["all"]) };

test("people filters read department, group and status", () => {
  const m = person({ units: [{ id: "web" }], groups: [{ id: "all" }] });
  assert.ok(matchesFilter(m, { ...none, units: subtreeIds(items, "sales") }));
  assert.ok(!matchesFilter(m, { ...none, units: new Set(["alone"]) }));
  assert.ok(matchesFilter(m, { ...none, group: NO_GROUP }), "the group with everybody does not count");
  assert.ok(!matchesFilter(m, { ...none, group: "g1" }));
  assert.ok(!matchesFilter(m, { ...none, status: "suspended" }));
});

test("what a person can do comes from enabled activities and names its sources", () => {
  const d = (key: string, enabled: boolean) => ({ key, enabled, holders: [{ id: "a", name: "A" }] }) as DutyCoverage;
  assert.deepEqual(dutiesByMember([d("x", true), d("y", false)]).get("a"), ["x"]);
  const m = person({ roles: [{ via_group: "PMO" }, { via_group: "PMO" }, { via_group: null }] });
  assert.deepEqual(sourcesOf(m), { groups: ["PMO"], direct: true });
});
