// Test del costruttore unico di condizioni: conversione da e verso la sintassi testuale,
// senza perdite. `pnpm test` (node:test).
import { test } from "node:test";
import assert from "node:assert/strict";
import { setLang } from "../src/i18n/core.ts";

await setLang("it", false);
import { completeRows, fromGroups, phrase, toGroups } from "../src/configHub/groups.ts";
import { conditionError, factValueNames } from "../src/pages/processEditor/model.ts";
import { unknownValues } from "../src/pages/processEditor/unknownValues.ts";

test("ogni condizione a righe semplici torna uguale dopo testo → gruppi → testo", () => {
  for (const src of [
    "estimate_max: >50000",
    "driver: normativo, strategico",
    "-driver: operativo",
    "role.sponsor: presente",
    "role.sponsor: assente",
    "mandatory: sì",
    'unit: "Area Clienti"',
    "driver: normativo oppure mandatory: sì",
    "estimate_max: >=10000 estimate_max: <250000",
    "regulatory_deadline: <2027-01-01",
    // «e» dentro «oppure»: prima non si esprimeva con le righe, ora sono due gruppi.
    "critical_function: sì criticality: high, critical oppure internet_exposed: sì",
    "a: 1 b: 2 oppure c: 3 d: 4 oppure e: assente",
  ]) {
    const g = toGroups(src);
    assert.ok(g, src);
    assert.equal(fromGroups(g), src, src);
    assert.equal(conditionError(fromGroups(g)), null, src);
  }
});

test("i gruppi sono le alternative, le righe di un gruppo sono tutte vere", () => {
  const g = toGroups("a: 1 b: 2 oppure c: 3")!;
  assert.equal(g.length, 2);
  assert.equal(g[0].length, 2);
  assert.equal(g[1].length, 1);
  assert.deepEqual(g[1][0], { fact: "c", op: "is", values: ["3"] });
});

test("la condizione vuota è un solo gruppo vuoto", () => {
  assert.deepEqual(toGroups(""), [[]]);
  assert.equal(fromGroups([[]]), "");
  assert.equal(completeRows([[]]), 0);
});

test("una condizione che le righe non esprimono resta testo (null) e non si perde", () => {
  assert.equal(toGroups("-estimate_max: >10"), null);
  assert.equal(toGroups("driver normativo"), null);
  assert.equal(toGroups("x: >5, presente"), null);
});

test("righe incomplete e gruppi vuoti non finiscono nel testo", () => {
  assert.equal(
    fromGroups([[{ fact: "x", op: "is", values: [] }], [{ fact: "y", op: "absent", values: [] }]]),
    "y: assente",
  );
  assert.equal(fromGroups([[], [{ fact: "y", op: "yes", values: [] }]]), "y: sì");
  assert.equal(
    completeRows([
      [
        { fact: "x", op: "is", values: [] },
        { fact: "y", op: "no", values: [] },
      ],
    ]),
    1,
  );
});

test("valori con spazi o parole riservate si virgolettano e tornano uguali", () => {
  const src = 'unit: "Area Clienti", IT oppure nota: "presente"';
  const g = toGroups(src)!;
  assert.equal(fromGroups(g), src);
  assert.deepEqual(g[0][0].values, ["Area Clienti", "IT"]);
});

test("la frase in parole usa i nomi dei dati e «e» / «oppure»", () => {
  const names = { critical_function: "Funzione critica", criticality: "Criticità" };
  assert.equal(
    phrase("critical_function: sì criticality: alta, critica", names),
    "Funzione critica è sì e Criticità è alta, critica",
  );
  assert.equal(
    phrase("critical_function: sì oppure criticality: alta", names),
    "Funzione critica è sì oppure Criticità è alta",
  );
  assert.equal(phrase("", names), "");
});

test("la frase mostra il nome dei valori che sono codici; un valore senza nome resta com'è", () => {
  const names = { data_classification: "Classificazione dei dati", criticality: "Criticità", driver: "Motivazione" };
  const values = factValueNames([
    { key: "data_classification", value_names: { personal: "dati personali", financial: "dati finanziari" } },
    { key: "criticality", value_names: { high: "alta" } },
    { key: "driver" },
  ]);
  assert.equal(
    phrase("data_classification: personal, financial -criticality: high", names, values),
    "Classificazione dei dati è dati personali, dati finanziari e Criticità non è alta",
  );
  // Codice scritto in maiuscolo, valore senza nome, dato senza nomi dei valori.
  assert.equal(
    phrase("data_classification: Personal, personali driver: normativo", names, values),
    "Classificazione dei dati è dati personali, personali e Motivazione è normativo",
  );
  // Senza i nomi dei valori la frase resta quella di prima: i codici.
  assert.equal(phrase("data_classification: personal", names), "Classificazione dei dati è personal");
});

test("un valore scritto col nome che il server riconosce non è segnalato; uno sbagliato sì", () => {
  const facts = [
    {
      key: "max_criticality",
      name: "Criticità",
      kind: "text" as const,
      source: "module" as const,
      values: ["low", "medium", "high", "critical"],
      value_names: { critical: "critica" },
      aliases: ["bassa", "media", "alta", "critica"],
    },
  ];
  const wrong = (src: string) => unknownValues(toGroups(src)!, facts).map((u) => u.value);
  assert.deepEqual(wrong("max_criticality: critica"), []);
  assert.deepEqual(wrong("max_criticality: Alta, critical"), []);
  assert.deepEqual(wrong("max_criticality: critca"), ["critca"]);
  // Il nome leggibile da solo non basta: il server confronta il codice, quindi l'avviso resta.
  assert.deepEqual(
    unknownValues(toGroups('category: "in corso"')!, [
      {
        key: "category",
        name: "Categoria",
        kind: "text",
        source: "base",
        values: ["doing"],
        value_names: { doing: "in corso" },
      },
    ]).length,
    1,
  );
});
