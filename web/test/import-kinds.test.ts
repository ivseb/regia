// Che cosa si apre in Configurazione → Import secondo i permessi. `pnpm test` (node:test).
import { test } from "node:test";
import assert from "node:assert/strict";
import { IMPORT_KINDS, importKinds, openedImport } from "../src/lib/importKinds.ts";

test("chi non può importare niente non ha un'importazione aperta", () => {
  assert.deepEqual(importKinds(["element.read"]), []);
  assert.equal(openedImport(["element.read"]), undefined);
  assert.equal(openedImport(["element.read"], "costs"), undefined);
});

test("chi può importare apre quella chiesta, o la prima permessa", () => {
  assert.equal(openedImport(["finance.write"]), "costs");
  // L'organigramma lo importa chi lo gestisce, non chi tiene i budget.
  assert.equal(openedImport(["finance.write"], "organization"), "costs");
  assert.equal(openedImport(["finance.write"], "work"), "costs");
  assert.equal(openedImport(["finance.write"], "groups"), "costs");
  assert.equal(openedImport(["tenant.admin"], "groups"), "groups");
  assert.equal(openedImport(["*"]), "work");
  for (const perm of ["*", "tenant.admin", "finance.write", "architecture.write"])
    assert.ok(IMPORT_KINDS.includes(openedImport([perm])!));
});
