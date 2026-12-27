import assert from "node:assert/strict";
import test from "node:test";
import { parseRate, parseThresholds } from "../src/pages/finance/settings-model.ts";

test("exchange rate reads comma and dot, refuses text, zero and negatives", () => {
  assert.equal(parseRate("0,92"), 0.92);
  assert.equal(parseRate(" 1.0845 "), 1.0845);
  for (const bad of ["", "0", "-1", "abc", "1,2,3"]) assert.equal(parseRate(bad), null);
});

test("thresholds are sorted and unique, and one unreadable value stops them all", () => {
  assert.deepEqual(parseThresholds("100, 80 80%"), [80, 100]);
  for (const bad of ["", "ottanta", "80, x", "0", "201", "80,5,-3"]) assert.equal(parseThresholds(bad), null);
});
