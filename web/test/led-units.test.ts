import assert from "node:assert/strict";
import { test } from "node:test";
import type { OrgUnitNode } from "../src/api";
import { ledUnits, ledUnitsLabel } from "../src/pages/organization/ledUnits.ts";
import { branchesOf } from "../src/pages/organization/orgTree.ts";

const unit = (id: string, parent_id: string | null, manager_id: string | null = null) =>
  ({ id, name: id, kind: "department", parent_id, manager_id }) as unknown as OrgUnitNode;
const items = [
  unit("company", null, "boss"),
  unit("digital", "company", "tiziano"),
  unit("app", "digital"),
  unit("claims", "company"),
  unit("branch", null, "tiziano"),
];

test("a lead sees the units they lead with those below, not the rest of the company", () => {
  const { led, within } = ledUnits(items, "tiziano");
  assert.deepEqual(
    led.map((u) => u.id),
    ["digital", "branch"],
  );
  assert.deepEqual(
    within.map((u) => u.id),
    ["digital", "app", "branch"],
  );
  assert.deepEqual(
    branchesOf(within).map((b) => [b.unit.id, b.children.length]),
    [
      ["digital", 1],
      ["branch", 0],
    ],
  );
  assert.equal(ledUnits(items, "boss").within.length, 4);
});

test("nobody leads the units without a lead", () => {
  assert.equal(ledUnits(items, undefined).led.length, 0);
  assert.equal(ledUnits(items, "someone").within.length, 0);
});

test("the name follows how many units a person leads, and programmes keep their own name", () => {
  assert.deepEqual(ledUnitsLabel(["department"]), ["organization.mine.units", { count: 1 }]);
  assert.deepEqual(ledUnitsLabel(["program", "team"]), ["organization.mine.units", { count: 2 }]);
  assert.deepEqual(ledUnitsLabel(["program"]), ["organization.mine.programs", { count: 1 }]);
  assert.deepEqual(ledUnitsLabel([]), ["organization.mine.units", { count: 1 }]);
});
