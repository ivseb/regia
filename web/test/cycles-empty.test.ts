// L'elenco dei cicli vuoto dice quale filtro lo svuota.
import { test } from "node:test";
import assert from "node:assert/strict";
import { cyclesEmpty } from "../src/pages/test/cyclesEmpty.ts";

test("an empty cycle list names the filter that empties it", () => {
  assert.equal(cyclesEmpty({}, "open"), "open");
  assert.equal(cyclesEmpty({}, "closed"), "closed");
  assert.equal(cyclesEmpty({}, "all"), "none");
  assert.equal(cyclesEmpty({ q: "log" }, "all"), "filtered");
  assert.equal(cyclesEmpty({ kind: "regression" }, "open"), "filtered");
});
