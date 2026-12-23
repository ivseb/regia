import assert from "node:assert/strict";
import { test } from "node:test";
import { headingText } from "../src/lib/markdownHeading.ts";

test("un titolo Markdown si legge senza i cancelletti", () => {
  assert.equal(headingText("## Che cosa può succedere"), "Che cosa può succedere");
  assert.equal(headingText("# Titolo ##"), "Titolo");
});

test("un numero o un testo qualunque non è un titolo", () => {
  for (const line of ["#12 da rivedere", "Vedi # qui", "##", ""]) assert.equal(headingText(line), null);
});
