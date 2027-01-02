// L'origine scelta in una pagina vale anche nell'altra che la ricorda con la stessa chiave.
import { test } from "node:test";
import assert from "node:assert/strict";
import { readSource, writeSource } from "../src/lib/sourceMemory.ts";

test("a chosen source is read the same by pages with different starting values", () => {
  for (const chosen of ["", "internal", "third_party"] as const) {
    const saved = writeSource(chosen);
    assert.equal(readSource(saved, ""), chosen);
    assert.equal(readSource(saved, "internal"), chosen);
  }
});

test("without a choice each page keeps its own starting value", () => {
  assert.equal(readSource(null, "internal"), "internal");
  assert.equal(readSource(null, ""), "");
});
