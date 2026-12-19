import assert from "node:assert/strict";
import { test } from "node:test";
import { areaHeader, bindAreaMember, observeArea, readArea, selectArea } from "../src/areaContext.ts";

test("workspace follows the active membership and ignores the overview for list requests", () => {
  let changes = 0;
  const stop = observeArea(() => changes++);
  bindAreaMember("first");
  selectArea("first", "digital");
  assert.equal(areaHeader(), "digital");
  bindAreaMember("second");
  assert.equal(areaHeader(), "");
  selectArea("second", "all");
  assert.equal(readArea(), "all");
  assert.equal(areaHeader(), "");
  stop();
  bindAreaMember("first");
  assert.equal(areaHeader(), "digital");
  selectArea("first", "");
  bindAreaMember("");
  assert.equal(areaHeader(), "");
  assert.equal(changes, 2);
});
