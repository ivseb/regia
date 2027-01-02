import assert from "node:assert/strict";
import test from "node:test";
import { freeText } from "../src/views/freeText.ts";

test("il testo cercato diventa parole, una chiave resta una chiave", () => {
  assert.equal(freeText("req-12"), "REQ-12");
  assert.equal(freeText('pagamenti: "nuovi" a*'), "pagamenti nuovi a");
  assert.equal(freeText("nuovi pagamenti"), "nuovi pagamenti*");
  assert.equal(freeText('  ":  '), null);
});

test("una ricerca che comincia con «oppure» non allunga il filtro che la precede", () => {
  assert.equal(freeText("oppure pagamenti"), '"oppure" pagamenti*');
});
