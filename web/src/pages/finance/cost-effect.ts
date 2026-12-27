// L'effetto di una fattura o di un ordine sui soldi del suo lavoro, detto prima di registrarlo.
import type { CostEntry, WorkMoney } from "../../api";

export type CostEffect = {
  key: "overOrder" | "drawsOrder" | "overBudget" | "noBudget" | "fits";
  tone: "ok" | "warn" | "bad";
  /** L'ordine prima e dopo (drawsOrder). */
  from: number;
  to: number;
  /** Di quanto si supera, o quanto resta. */
  by: number;
};

/** Il numero del documento come l'ha scritto la persona; senza numero il server tiene un'impronta, che non si mostra. */
export const documentNumber = (ref: string | null, none = "") =>
  (ref ?? "").replace(/^ref:/, "").replace(/^sha:.*/, none);

export const orderName = (o: Pick<CostEntry, "source_ref" | "supplier" | "element_title" | "description">) => {
  return [documentNumber(o.source_ref), o.supplier].filter(Boolean).join(" ") || o.description || o.element_title;
};

/** work manca finché i suoi soldi non sono arrivati: allora si dice solo ciò che si sa dell'ordine. */
export function costEffect(
  amount: number,
  work: WorkMoney | undefined,
  order: Pick<CostEntry, "open_base_cents"> | undefined,
): CostEffect | null {
  const e = (key: CostEffect["key"], tone: CostEffect["tone"], by: number, from = 0, to = 0): CostEffect => ({
    key,
    tone,
    by,
    from,
    to,
  });
  if (order) {
    const open = order.open_base_cents;
    const beyond = amount - open;
    // Fino a ciò che resta dell'ordine i soldi erano già contati: solo l'eccedenza pesa sul budget.
    if (beyond > 0) {
      const left = work && work.approved_cents > 0 ? work.left_cents - beyond : 0;
      return left < 0 ? e("overBudget", "bad", -left) : e("overOrder", "warn", beyond);
    }
    return e("drawsOrder", "ok", 0, open, open - amount);
  }
  if (!work) return null;
  if (work.approved_cents === 0) return e("noBudget", "warn", amount);
  const left = work.left_cents - amount;
  return left < 0 ? e("overBudget", "bad", -left) : e("fits", "ok", left);
}
