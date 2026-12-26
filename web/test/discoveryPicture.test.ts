import assert from "node:assert/strict";
import { test } from "node:test";
import type { PictureItem } from "../src/api/discoveryAssistantApi.ts";
import { byArea, ofKind } from "../src/pages/discovery/pictureItems.ts";

const item = (id: string, over: Partial<PictureItem> = {}): PictureItem => ({
  id,
  kind: "known",
  area: "Oggi",
  text: id,
  cites: [],
  parts: [],
  ...over,
});

test("the picture lists open entries first and groups facts by area", () => {
  const items = [
    item("c1", { kind: "conflict", mark: "done" }),
    item("c2", { kind: "conflict" }),
    item("i1", { kind: "insight", mark: "dropped" }),
    item("i2", { kind: "insight", mark: "kept" }),
    item("a"),
    item("b", { area: "Costi" }),
    item("c", { mark: "done" }),
  ];
  const ids = (list: PictureItem[]) => list.map((x) => x.id);
  assert.deepEqual(ids(ofKind(items, "conflict")), ["c2", "c1"]);
  assert.deepEqual(ids(ofKind(items, "insight")), ["i2", "i1"]);
  assert.deepEqual(
    byArea(ofKind(items, "known")).map((x) => [x.area, ids(x.items)]),
    [
      ["Oggi", ["a", "c"]],
      ["Costi", ["b"]],
    ],
  );
});
