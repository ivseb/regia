import { test } from "node:test";
import assert from "node:assert/strict";
import { availableTools, suggestedTools, toolLimit, toolPaths } from "../src/pages/todo/homeTools.ts";

test("più incarichi danno precedenza a una destinazione per ruolo", () => {
  assert.deepEqual(suggestedTools(["project_manager", "team"], toolPaths), [
    "/projects",
    "/delivery/my-work",
    "/control-room",
  ]);
  assert.deepEqual(suggestedTools(["constructor", "team", "team"], toolPaths), [
    "/delivery/my-work",
    "/delivery/board",
    "/time",
  ]);
  assert.deepEqual(suggestedTools(["admin"], new Set(["/processes"])), ["/processes"]);
  assert.deepEqual(suggestedTools([], toolPaths), []);
});

test("le scelte seguono il menu corrente e scartano voci duplicate, obsolete o malformate", () => {
  const menu = new Set(["/projects", "/varie", "/control-room", "/requests", "/portal"]);
  assert.deepEqual(availableTools(null, menu), []);
  assert.deepEqual(availableTools({ path: "/control-room" }, menu), []);
  assert.deepEqual(
    availableTools(
      ["/varie", 1, "/control-room", "/settings", "/control-room", "/projects", "/portal", "/requests"],
      menu,
    ),
    ["/control-room", "/projects", "/portal"],
  );
  assert.equal(availableTools([...toolPaths], toolPaths).length, toolLimit);
});
