import assert from "node:assert/strict";
import { test } from "node:test";
import { bindScopeMember, isScopedPage, scopeHeader, selectScope } from "../src/lib/scopeContext.ts";

test("pages the server does not narrow neither show nor send the scope", () => {
  bindScopeMember("m1");
  selectScope("m1", "program-1");
  for (const path of [
    "/finance",
    "/budget",
    "/campaigns",
    "/campaigns/c1",
    "/time",
    "/time/report",
    "/projects/oversight",
  ]) {
    assert.equal(isScopedPage(path), false, path);
    assert.equal(scopeHeader(path), "", path);
  }
  for (const path of [
    "/",
    "/projects",
    "/requests",
    "/roadmap",
    "/delivery/board",
    "/timeline",
    "/devsecops/vulnerabilities",
  ]) {
    assert.equal(isScopedPage(path), true, path);
    assert.equal(scopeHeader(path), "program-1", path);
  }
  selectScope("m1", "all");
  assert.equal(scopeHeader("/projects"), "");
});
