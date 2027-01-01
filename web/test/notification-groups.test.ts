import { test } from "node:test";
import assert from "node:assert/strict";
import type { Notification } from "../src/api/index.ts";
import { groupByElement } from "../src/pages/todo/notifications/groups.ts";

function notice(
  id: string,
  key: string,
  kind: Notification["kind"],
  payload: Notification["payload"] = {},
): Notification {
  return {
    id,
    kind,
    payload,
    element_id: key,
    element_key: key,
    title: "",
    type: "request",
    actor_name: "",
    read_at: null,
    created_at: "2026-03-10T10:00:00Z",
  };
}

test("each approval stays visible beside the other notices on the same item", () => {
  const items = [notice("a", "R-1", "comment"), notice("b", "R-1", "approval"), notice("c", "R-1", "mention")];
  const groups = groupByElement(items);
  assert.deepEqual(
    groups.map((g) => g.items.map((n) => n.id)),
    [["a", "c"], ["b"]],
  );
  assert.equal(groups[1].key, "");
});

test("only the portal combines ordinary advances on different requests in the same hour", () => {
  const move = { to: "Accettata" };
  const items = [
    notice("a", "R-1", "phase", move),
    notice("b", "R-2", "phase", move),
    notice("c", "R-3", "phase", { ...move, approved: true }),
    notice("d", "R-4", "phase", { ...move, withdrawn: true }),
    { ...notice("e", "R-5", "phase", move), created_at: "2026-03-10T09:59:59Z" },
  ];
  assert.equal(groupByElement(items).length, items.length);
  const groups = groupByElement(items, true);
  assert.equal(groups.length, 4);
  assert.equal(groups[0].bundle?.to, move.to);
  assert.deepEqual(
    groups[0].items.map((n) => n.id),
    ["a", "b"],
  );
});
