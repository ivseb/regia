import assert from "node:assert/strict";
import { test } from "node:test";
import type { CoverageItem } from "../src/api/grcApi.ts";
import { coverageShown } from "../src/pages/grc/coverageTree.ts";

const item = (ref: string, parent: string, status: string) =>
  ({ id: ref, ref, parent, status, assessable: status !== "" }) as CoverageItem;
const refs = (items: CoverageItem[]) => items.map((it) => it.ref);

const catalog = [
  item("A", "", ""),
  item("A.1", "A", ""),
  item("A.1.1", "A.1", "covered"),
  item("A.1.2", "A.1", "no_control"),
  item("B", "", ""),
  item("B.1", "B", "covered"),
];

test("only what is to fix, with the headings above it", () => {
  assert.deepEqual(refs(coverageShown(catalog, false)), refs(catalog));
  assert.deepEqual(refs(coverageShown(catalog, true)), ["A", "A.1", "A.1.2"]);
});

test("with everything in place no heading is left on its own", () => {
  assert.deepEqual(coverageShown([catalog[4], catalog[5]], true), []);
});
