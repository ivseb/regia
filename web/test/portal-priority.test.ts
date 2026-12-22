import { test } from "node:test";
import assert from "node:assert/strict";
import { toWrite, portalPriority } from "../src/pages/portal/portalPriority.ts";

const br = { name: "BR", project: "P-1", author: true, approver: false, page_key: "DOC-1", status: "pending" as const };
test("Il portale dà precedenza alle azioni di chi legge rispetto alle previsioni generiche", () => {
  assert.equal(portalPriority(true, false, [], false), "decisione");
  assert.equal(portalPriority(false, true, [br], true), "chiarimento");
  assert.equal(portalPriority(false, false, [br], true), "documenti");
  assert.equal(portalPriority(false, false, [], true), "progetto");
  assert.equal(portalPriority(false, false, [], false), "percorso");
});
test("La scrittura richiede un autore e una pagina disponibile, fuori firma", () => {
  assert.ok(toWrite(br));
  assert.ok(!toWrite({ ...br, author: false }));
  assert.ok(!toWrite({ ...br, page_key: "" }));
  assert.ok(!toWrite({ ...br, status: "delivered" }));
  assert.ok(!toWrite({ ...br, page_category: "in_progress" }));
});
