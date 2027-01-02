import assert from "node:assert/strict";
import { test } from "node:test";
import type { FieldConfig } from "../src/api/fieldsApi.ts";
import { fieldsInOrder } from "../src/pages/elements/fieldOrder.ts";

const field = (key: string, ordinal: number, more = {}) =>
  ({ key, name: key, archived: false, types: [{ type: "risk", ordinal }], ...more }) as unknown as FieldConfig;

test("the order to save holds every field in use of the type, in its place", () => {
  const items = [
    field("c", 2),
    field("a", 0),
    field("old", 1, { archived: true }),
    field("b", 1),
    field("x", 0, { types: [] }),
  ];
  assert.deepEqual(
    fieldsInOrder(items, "risk").map((f) => f.key),
    ["a", "b", "c"],
  );
});
