import test from "node:test";
import assert from "node:assert/strict";
import { plan, verify, filters } from "./e2e.mjs";

test("balance files without losing new cases", () => {
  const tests = ["a", "b", "a", "c", "d"].map((file, id) => ({ file, id }));
  const groups = plan(tests, { a: 20000, b: 30000, c: 20000 }, 2);
  assert.deepEqual(
    groups.map((g) => g.ms),
    [40000, 40000],
  );
  assert.deepEqual(groups, plan(tests, { a: 20000, b: 30000, c: 20000 }, 2));
  assert.deepEqual(groups.find((g) => g.files.includes("a")).ids, [0, 2, 3]);
});

test("reject missing duplicate unexpected and empty groups", () => {
  for (const groups of [[[1], [1]], [[1], [3]], [[1]], [[1, 2], []]]) assert.throws(() => verify([1, 2], groups));
});

test("playwright paths match one file only", () => {
  const [pattern] = filters(["e2e/first/a+b.spec.ts"]);
  assert.match("/repo/web/e2e/first/a+b.spec.ts", new RegExp(pattern));
  assert.doesNotMatch("/repo/web/e2e/first/ab.spec.ts", new RegExp(pattern));
});
