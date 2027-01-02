import assert from "node:assert/strict";
import { test } from "node:test";
import type { Cell, Matrix, RiskItem, RiskRegister } from "../src/api/riskApi";
import { matrixOf, risksInCell, risksShown } from "../src/pages/risk/matrixRisks.ts";

const first = { id: "a" } as Matrix;
const cell = { likelihood: 2, impact: 3, count: 1 } as Cell;
const at = (likelihood: number, impact: number) => ({ likelihood, impact }) as RiskItem["residual"];
const risk = (key: string, matrix_id: string, residual: RiskItem["residual"], inherent = at(5, 5)) =>
  ({ key, matrix_id, residual, inherent }) as RiskItem;

test("a cell lists only the risks of its own matrix", () => {
  const items = [
    risk("R-1", "a", at(2, 3)),
    risk("R-2", "b", at(2, 3)),
    risk("R-3", "a", at(1, 1)),
    risk("R-4", "a", null),
  ];
  assert.deepEqual(
    risksInCell(items, first, "residual", cell).map((r) => r.key),
    ["R-1"],
  );
  assert.deepEqual(risksInCell(items, first, "inherent", cell), []);
  assert.equal(risksShown([cell, { ...cell, count: 4 }]), 5);
});

test("the register colours with its matrix only the risks that use it", () => {
  const r = { matrix: first } as RiskRegister;
  assert.equal(matrixOf(r, risk("R-1", "a", null)), first);
  assert.equal(matrixOf(r, risk("R-2", "b", null)), undefined);
});
