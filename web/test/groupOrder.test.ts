import assert from "node:assert/strict";
import { test } from "node:test";
import { inGroupOrder } from "../src/lib/groupOrder.ts";

test("items follow the order in which their groups are read, and unseen groups are left out", () => {
  const items = ["page:a", "risk:b", "action:c", "page:d", "ghost:e"].map((id) => ({ id, group: id.split(":")[0] }));
  assert.deepEqual(
    inGroupOrder(items, ["action", "risk", "page"]).map((i) => i.id),
    ["action:c", "risk:b", "page:a", "page:d"],
  );
});
