// Rischi e matrici: con più matrici una stessa coppia probabilità × impatto vuol dire cose diverse. Logica pura,
// provata in web/test/matrixRisks.test.ts.
import type { Cell, Matrix, RiskItem, RiskRegister } from "../../api/riskApi";

/** I rischi di una cella della griglia, che è di una matrice sola. */
export function risksInCell(items: readonly RiskItem[], matrix: Matrix, mode: "residual" | "inherent", cell: Cell) {
  return items.filter(
    (r) => r.matrix_id === matrix.id && r[mode]?.likelihood === cell.likelihood && r[mode]?.impact === cell.impact,
  );
}

export const risksShown = (cells: readonly Cell[]) => cells.reduce((n, c) => n + c.count, 0);

/** La matrice del registro colora solo i rischi che la usano: gli altri portano già il tono della loro fascia. */
export const matrixOf = (r: RiskRegister, it: RiskItem) =>
  r.matrix && it.matrix_id === r.matrix.id ? r.matrix : undefined;
