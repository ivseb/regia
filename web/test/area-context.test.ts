import assert from "node:assert/strict";
import { test } from "node:test";
import { scopeHeader, bindScopeMember, observeScope, readScope, selectScope } from "../src/lib/scopeContext.ts";

test("workspace follows the active membership and ignores the overview for list requests", () => {
  let changes = 0;
  const stop = observeScope(() => changes++);
  bindScopeMember("first");
  selectScope("first", "digital");
  assert.equal(scopeHeader(), "digital");
  bindScopeMember("second");
  assert.equal(scopeHeader(), "");
  selectScope("second", "all");
  assert.equal(readScope(), "all");
  assert.equal(scopeHeader(), "");
  stop();
  bindScopeMember("first");
  assert.equal(scopeHeader(), "digital");
  selectScope("first", "");
  bindScopeMember("");
  assert.equal(scopeHeader(), "");
  assert.equal(changes, 2);
});
