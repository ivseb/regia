import { test } from "node:test";
import assert from "node:assert/strict";
import { daScrivere, prioritaPortale } from "../src/pages/portalPriorita.ts";

const br = { name: "BR", project: "P-1", author: true, approver: false, page_key: "DOC-1", status: "pending" as const };
test("Il portale dà precedenza alle azioni di chi legge rispetto alle previsioni generiche", () => {
  assert.equal(prioritaPortale(true, false, [], false), "decisione");
  assert.equal(prioritaPortale(false, true, [br], true), "chiarimento");
  assert.equal(prioritaPortale(false, false, [br], true), "documenti");
  assert.equal(prioritaPortale(false, false, [], true), "progetto");
  assert.equal(prioritaPortale(false, false, [], false), "percorso");
});
test("La scrittura richiede un autore e una pagina disponibile, fuori firma", () => {
  assert.ok(daScrivere(br));
  assert.ok(!daScrivere({ ...br, author: false }));
  assert.ok(!daScrivere({ ...br, page_key: "" }));
  assert.ok(!daScrivere({ ...br, status: "delivered" }));
  assert.ok(!daScrivere({ ...br, page_category: "in_progress" }));
});
