import { test } from "node:test";
import assert from "node:assert/strict";
import { availableTools, suggestedTools, toolLimit, toolPaths } from "../src/homeTools.ts";

test("più incarichi danno precedenza a una destinazione per ruolo", () => {
  assert.deepEqual(suggestedTools(["project_manager", "team"], toolPaths), [
    "/progetti",
    "/delivery/mio-lavoro",
    "/cabina",
  ]);
  assert.deepEqual(suggestedTools(["constructor", "team", "team"], toolPaths), [
    "/delivery/mio-lavoro",
    "/delivery/board",
    "/tempo",
  ]);
  assert.deepEqual(suggestedTools(["admin"], new Set(["/processi"])), ["/processi"]);
  assert.deepEqual(suggestedTools([], toolPaths), []);
});

test("le scelte seguono il menu corrente e scartano voci duplicate, obsolete o malformate", () => {
  const menu = new Set(["/progetti", "/varie", "/cabina", "/richieste", "/portale"]);
  assert.deepEqual(availableTools(null, menu), []);
  assert.deepEqual(availableTools({ path: "/cabina" }, menu), []);
  assert.deepEqual(
    availableTools(["/varie", 1, "/cabina", "/configurazione", "/cabina", "/progetti", "/portale", "/richieste"], menu),
    ["/cabina", "/progetti", "/portale"],
  );
  assert.equal(availableTools([...toolPaths], toolPaths).length, toolLimit);
});
