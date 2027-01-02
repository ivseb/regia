import assert from "node:assert/strict";
import { test } from "node:test";
import { isLastLink, toggleLinkType } from "../src/pages/ea/diagramLinks.ts";

const all = ["calls", "reads", "writes"];

test("turning links off one by one never brings them all back", () => {
  let shown: string[] = [];
  shown = toggleLinkType(all, shown, "calls", false);
  assert.deepEqual(shown, ["reads", "writes"]);
  shown = toggleLinkType(all, shown, "reads", false);
  assert.ok(isLastLink(all, shown, "writes"));
  assert.deepEqual(toggleLinkType(all, shown, "writes", false), ["writes"]);
});

test("turning them all on again is the same as «all»", () => {
  assert.deepEqual(toggleLinkType(all, ["reads", "writes"], "calls", true), []);
  assert.ok(!isLastLink(all, [], "calls"));
});
