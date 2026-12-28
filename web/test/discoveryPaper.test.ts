import assert from "node:assert/strict";
import { test } from "node:test";
import { openChoices, readGrid, splitParts, writeGrid } from "../src/pages/discovery/paperGrid.ts";

const table = "| Domanda | A chi |\n| --- | --- |\n| Entro quando? | Marta |\n| Chi la segue? |  |";
const part = (key: string, text = "") => ({ key, text, cites: [] });

test("una tabella si corregge casella per casella e torna uguale", () => {
  const grid = readGrid(table)!;
  assert.deepEqual(grid.rows, [
    ["Entro quando?", "Marta"],
    ["Chi la segue?", ""],
  ]);
  assert.equal(writeGrid(grid), table);
});

test("nelle caselle barre e a capo non rompono la tabella; le righe vuote non si salvano", () => {
  const text = writeGrid({
    heads: ["A", "B"],
    rows: [
      ["uno | due\ntre", "x"],
      [" ", ""],
    ],
  });
  assert.equal(text, "| A | B |\n| --- | --- |\n| uno / due tre | x |");
  assert.equal(writeGrid({ heads: ["A"], rows: [[""]] }), "");
});

test("un testo o un elenco non sono una tabella", () => {
  assert.equal(readGrid("- una voce\n- un'altra"), undefined);
  assert.equal(readGrid("| solo una riga |"), undefined);
});

test("le applicazioni stanno dopo ciò che si chiede e le cose da decidere si contano", () => {
  const parts = [part("summary"), part("scope"), part("decide", table), part("own-1")];
  assert.deepEqual(
    splitParts(parts).rest.map((p) => p.key),
    ["decide", "own-1"],
  );
  assert.equal(openChoices(parts), 2);
  assert.equal(openChoices([part("decide", "Niente da decidere")]), 0);
});
