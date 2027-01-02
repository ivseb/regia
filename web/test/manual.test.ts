import { test } from "node:test";
import assert from "node:assert/strict";
import { manualUrl } from "../src/lib/manual.ts";

test("manual chooses the most specific help without sending record identifiers", () => {
  const site = "https://ivseb.github.io/regia/";
  assert.equal(manualUrl("/architecture/continuity/bia", "it"), site + "manual/continuity/");
  assert.equal(manualUrl("/projects/PRJ-42/plan", "en"), site + "en/manual/projects/");
  assert.equal(manualUrl("/settings/ai/usage", "it"), site + "manual/ai/");
  assert.equal(manualUrl("/testing-other", "en"), site + "en/manual/");
});
