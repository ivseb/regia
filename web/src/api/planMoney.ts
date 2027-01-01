/** Quanto costa il piano di un progetto e quanti soldi ha (modules/projects/core/plan_money.go). */
export type PlanMoney = {
  /** Somma delle stime che ci sono: se ne mancano, il costo vero può essere più alto. */
  cost_cents: number;
  parts: number;
  missing_estimates: number;
  /** Il budget approvato, con gli anni promessi. */
  approved_cents: number;
};

/** Ciò che chi sblocca i soldi di un progetto legge prima di farlo. */
export type ReleaseCheck = { plan?: PlanMoney; not_started: boolean };

export const planOver = (m: PlanMoney) => Math.max(0, m.cost_cents - m.approved_cents);
