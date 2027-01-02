import assert from "node:assert/strict";
import { test } from "node:test";
import type { Item } from "../src/api/accessApi.ts";
import { bulkOf, decisionParam, itemFilter } from "../src/pages/access/campaignItems.ts";
import { validateCampaignSearch } from "../src/routeSearch.ts";

const item = (id: string, outcome: Item["outcome"], can_decide = true) => ({ id, outcome, can_decide }) as Item;

test("bulk actions touch only the items in view, even when more were selected before filtering", () => {
  const selected = ["a", "b", "c", "hidden-apply", "hidden-todo", "hidden-locked"];
  const bulk = bulkOf(
    [item("a", "none" as Item["outcome"]), item("b", "to_apply"), item("c", "idp_todo"), item("d", "failed")],
    selected,
  );
  assert.deepEqual(bulk, { ids: ["a", "b", "c"], canKeep: true, toApply: ["b"], outside: ["c"] });
  assert.deepEqual(bulkOf([], selected), { ids: [], canKeep: false, toApply: [], outside: [] });
});

test("an item in view that cannot be decided stops «keep all»", () => {
  assert.equal(bulkOf([item("a", "to_apply"), item("b", "to_apply", false)], ["a", "b"]).canKeep, false);
});

test("the address keeps the campaign filters and leaves the starting one out", () => {
  assert.equal(itemFilter({}, true).decision, "pending");
  assert.equal(itemFilter({}, false).decision, "");
  assert.equal(itemFilter({ decision: "all" }, true).decision, "");
  for (const open of [true, false])
    for (const value of ["", "pending", "keep", "revoke"])
      assert.equal(itemFilter(validateCampaignSearch({ decision: decisionParam(value, open) }), open).decision, value);
  assert.deepEqual(JSON.parse(JSON.stringify(validateCampaignSearch({ decision: "x", reviewer: "me", q: 42 }))), {
    q: "42",
  });
});
