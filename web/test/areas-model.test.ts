import { test } from "node:test";
import assert from "node:assert/strict";
import {
  areaChanges,
  areaRows,
  areaSums,
  bigCuts,
  fundAmounts,
  pasteDown,
  previousPeriod,
  readPasted,
  savedTexts,
} from "../src/pages/budget/areas-model.ts";
import type { AllocationNode, BudgetPeriod, OrgUnitNode } from "../src/api";

const unit = (id: string, parent_id: string | null, more: Partial<OrgUnitNode> = {}) =>
  ({
    id,
    name: id,
    parent_id,
    kind: parent_id ? "department" : "division",
    archived: false,
    manager_name: null,
    ...more,
  }) as OrgUnitNode;
const node = (id: string, org_unit_id: string | null, parent_id: string | null, allocated_cents: number) =>
  ({ id, org_unit_id, parent_id, allocated_cents, nature: null, archived: false }) as AllocationNode;

const units = [unit("Clienti", null), unit("Web", "Clienti"), unit("Negozi", "Clienti"), unit("IT", null)];

test("le righe seguono l'organigramma; un'unica società in cima non è un'area", () => {
  const rows = areaRows(
    [unit("Gruppo", null), ...units.map((u) => ({ ...u, parent_id: u.parent_id ?? "Gruppo" }))],
    [],
  );
  assert.deepEqual(
    rows.map((r) => [r.unit, r.depth, r.parent]),
    [
      ["Clienti", 0, null],
      ["Web", 1, "Clienti"],
      ["Negozi", 1, "Clienti"],
      ["IT", 0, null],
    ],
  );
});

test("la società non si mostra nemmeno se in cima ci sono anche reparti sciolti", () => {
  const rows = areaRows([unit("Spa", null, { kind: "company" }), unit("Vendite", "Spa"), unit("Privacy", null)], []);
  assert.deepEqual(rows.map((r) => r.unit).sort(), ["Privacy", "Vendite"]);
  assert.ok(rows.every((r) => r.depth === 0 && r.parent === null));
});

test("un'area che ha già i soldi resta sotto chi glieli ha dati anche se l'organigramma è cambiato", () => {
  const rows = areaRows(units, [node("r", null, null, 0), node("w", "Web", "r", 500)]);
  assert.equal(rows.find((r) => r.unit === "Web")!.parent, null);
});

test("un campo vuoto con unità sotto vale la loro somma, e si invia esplicito", () => {
  const rows = areaRows(units, []);
  const sums = areaSums(rows, { Web: "300", Negozi: "200", IT: "1.000" });
  assert.equal(sums.amount.get("Clienti"), 50_000);
  assert.equal(sums.left.get("Clienti"), 0);
  assert.equal(sums.total, 150_000);
  assert.deepEqual(
    areaChanges(rows, sums, {}).map((c) => [c.org_unit_id, c.amount_cents]),
    [
      ["Clienti", 50_000],
      ["Web", 30_000],
      ["Negozi", 20_000],
      ["IT", 100_000],
    ],
  );
});

test("si vede quanto resta da dividere, quanto è di troppo e che cosa non si legge", () => {
  const rows = areaRows(units, []);
  assert.equal(areaSums(rows, { Clienti: "600", Web: "300" }).left.get("Clienti"), 30_000);
  assert.equal(areaSums(rows, { Clienti: "100", Web: "300" }).left.get("Clienti"), -20_000);
  assert.deepEqual(areaSums(rows, { IT: "12,3,4", Web: "-5" }).unreadable.sort(), ["IT", "Web"]);
});

test("senza modifiche non si invia niente; cambiare il solo tipo di spesa si invia", () => {
  const rows = areaRows(units, [node("r", null, null, 100), node("i", "IT", "r", 100)]);
  const sums = areaSums(rows, savedTexts(rows));
  assert.deepEqual(areaChanges(rows, sums, {}), []);
  assert.deepEqual(areaChanges(rows, sums, { IT: "capex" }), [
    { allocation_id: "i", org_unit_id: "IT", amount_cents: 100, nature: "capex" },
  ]);
});

test("un'area che vale la somma dei suoi reparti li segue; una con un importo suo resta com'è", () => {
  const list = [unit("Div", null), unit("A", "Div"), unit("B", "Div")];
  const saved = (div: number) =>
    areaRows(list, [node("d", "Div", null, div), node("a", "A", "d", 37_000), node("b", "B", "d", 6_000)]);
  assert.deepEqual(savedTexts(saved(43_000)), { Div: "", A: "370", B: "60" });
  const sums = areaSums(saved(43_000), { ...savedTexts(saved(43_000)), A: "60" });
  assert.equal(sums.total, 12_000);
  assert.equal(savedTexts(saved(50_000)).Div, "500");
});

test("due colonne incollate da un foglio: i nomi doppi o sconosciuti si dicono, non si indovinano", () => {
  const rows = areaRows([...units, unit("Web2", "IT", { name: "Negozi" })], []);
  const { found, unknown } = readPasted("clienti\t450.000\nIT; 500000\nNegozi\t1\nSedi\t2\nWeb\tboh\n", rows);
  assert.deepEqual(found, { Clienti: "450.000", IT: "500.000" });
  assert.deepEqual(unknown, ["Negozi", "Sedi", "Web"]);
  const fund = { unit: "f1", name: "Fondo progetti" };
  assert.deepEqual(readPasted("Fondo progetti;1.100.000", [...rows, fund]).found, { f1: "1.100.000" });
});

test("più righe incollate in un campo riempiono i successivi; una sola si incolla come sempre", () => {
  const rows = areaRows(units, []);
  assert.deepEqual(pasteDown("a\t10\nb\t20\n", rows, "Web"), { Web: "10", Negozi: "20" });
  assert.equal(pasteDown("10", rows, "Web"), null);
});

test("si riparte dal periodo appena prima", () => {
  const p = (id: string, y: number) => ({ id, start_date: `${y}-01-01`, end_date: `${y}-12-31` }) as BudgetPeriod;
  assert.equal(previousPeriod([p("c", 2027), p("a", 2025), p("b", 2026)], p("c", 2027))?.id, "b");
  assert.equal(previousPeriod([p("c", 2027)], p("c", 2027)), undefined);
});

test("i fondi contano nel totale dell'anno e si salvano solo se cambiano", () => {
  const funds = [
    { id: "f", amount_cents: 100 },
    { id: "g", amount_cents: 200 },
  ] as Parameters<typeof fundAmounts>[0];
  const f = fundAmounts(funds, { f: "1.000", g: "2" });
  assert.equal(f.total, 100_200);
  assert.deepEqual(
    f.changes.map((c) => [c.fund_id, c.amount_cents]),
    [["f", 100_000]],
  );
  assert.equal(fundAmounts(funds, { f: "mille", g: "2" }).unreadable, true);
});

test("si segnalano solo i tagli oltre la soglia a chi aveva già dei soldi", () => {
  const rows = [
    { unit: "a", name: "A", saved: 5_000 },
    { unit: "b", name: "B", saved: 5_000 },
    { unit: "c", name: "C", saved: 0 },
  ];
  const now: Record<string, number> = { a: 3_000, b: 4_000, c: 0 };
  assert.deepEqual(
    bigCuts(rows, (u) => now[u], 1_000),
    ["A"],
  );
  assert.deepEqual(
    bigCuts(rows, (u) => now[u], null),
    [],
  );
});
