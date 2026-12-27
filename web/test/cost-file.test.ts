import { test } from "node:test";
import assert from "node:assert/strict";
import {
  costCsv,
  dateFormat,
  dropTitleRows,
  guessColumns,
  missingFields,
  rememberColumns,
} from "../src/pages/finance/cost-file.ts";

test("le colonne si riconoscono dal nome, ognuna per un campo solo", () => {
  const map = guessColumns(["Data", "Data documento", "Codice richiesta", "Importo", "N. ordine", "Società"]);
  assert.deepEqual(map, { Data: "entry_date", "Codice richiesta": "element", Importo: "amount", "N. ordine": "order" });
  assert.deepEqual(missingFields(map), []);
  assert.deepEqual(missingFields({ Data: "entry_date" }), ["amount", "element"]);
});

test("ciò che la persona ha scelto l'altra volta vince sul nome", () => {
  const header = ["Data", "Importo", "Totale", "Società"];
  const chosen = { Data: "entry_date", Totale: "amount", Società: "supplier" } as const;
  assert.deepEqual(guessColumns(header, rememberColumns(header, chosen)), chosen);
});

test("il formato delle date si legge dalle date", () => {
  assert.equal(dateFormat(["2027-01-05"]), "AAAA-MM-GG");
  assert.equal(dateFormat(["5/3/2027", "13/03/2027"]), "GG/MM/AAAA");
  assert.equal(dateFormat(["3/13/2027", "3/5/2027"]), "MM/GG/AAAA");
  assert.equal(dateFormat(["05.03.2027"]), "GG.MM.AAAA");
});

test("importi e date arrivano al server in una forma sola", () => {
  const rows = [
    ["Data", "Importo", "Richiesta", "Altro"],
    ["5/3/2027", "1.234,50", "DEM-1", "x"],
    ["06/03/2027", "430.000", "DEM-2", ""],
    ["07/03/2027", "1234.5600000001", 'DEM "3"; bis', ""],
    ["08/03/2027", "boh", "DEM-4", ""],
  ];
  const { csv, mapping } = costCsv(rows, guessColumns(rows[0]), "CONS");
  assert.equal(
    csv,
    'entry_date;amount;element\n05/03/2027;1234.50;DEM-1\n06/03/2027;430000.00;DEM-2\n07/03/2027;1234.56;"DEM ""3""; bis"\n08/03/2027;boh;DEM-4\n',
  );
  assert.deepEqual(mapping.defaults, { category: "CONS" });
  assert.equal(mapping.date_format, "GG/MM/AAAA");
});

test("le righe di titolo sopra le intestazioni si saltano, e si sa quante erano", () => {
  const rows = [[], ["Fatture passive 2027"], ["Data", "Importo ", "Richiesta"], ["05/01/2027", "10", "DEM-1"]];
  assert.deepEqual(dropTitleRows(rows), { rows: [["Data", "Importo", "Richiesta"], rows[3]], skipped: 2 });
  assert.deepEqual(
    dropTitleRows([
      ["A", "B"],
      ["1", "2"],
    ]).skipped,
    0,
  );
  assert.deepEqual(dropTitleRows([]).rows, []);
});
