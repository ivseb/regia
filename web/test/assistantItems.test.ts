import { test } from "node:test";
import assert from "node:assert/strict";
import { addItems, itemOfPath, MAX_ITEMS } from "../src/pages/ai/items.ts";

test("la chat parte dall'elemento della pagina, non dalle altre pagine", () => {
  assert.equal(itemOfPath("/e/WEB-12"), "WEB-12");
  assert.equal(itemOfPath("/requests/DEM-3/plan"), "DEM-3");
  assert.equal(itemOfPath("/devsecops/applications/APP-MOB"), "APP-MOB");
  for (const path of ["/", "/requests", "/documents/drafts/1", "/settings/elements/risk"])
    assert.equal(itemOfPath(path), "");
});

test("gli elementi si aggiungono senza doppioni e fino al limite", () => {
  assert.deepEqual(addItems(["A-1"], ["A-1", "A-2"]), ["A-1", "A-2"]);
  assert.equal(
    addItems(
      [],
      Array.from({ length: 12 }, (_, i) => `A-${i + 1}`),
    ).length,
    MAX_ITEMS,
  );
});
