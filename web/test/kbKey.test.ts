// Chiave proposta per un nuovo spazio dei documenti: `pnpm test` (node:test).
import { test } from "node:test";
import assert from "node:assert/strict";
import { proposeSpaceKey } from "../src/pages/knowledge/kbKey.ts";

test("la chiave dello spazio: iniziali e cifre, almeno tre caratteri", () => {
  assert.equal(proposeSpaceKey("Progetti 2026"), "PRO26");
  assert.equal(proposeSpaceKey("Documenti"), "DOC");
  assert.equal(proposeSpaceKey("Gestione documentale"), "GDE");
  assert.equal(proposeSpaceKey("Procedure operative interne"), "POI");
  assert.equal(proposeSpaceKey("Città"), "CIT");
  assert.equal(proposeSpaceKey("IT"), "IT");
  assert.equal(proposeSpaceKey("2026"), "S26");
  assert.equal(proposeSpaceKey(""), "");
});
