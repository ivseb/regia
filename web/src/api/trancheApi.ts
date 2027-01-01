// Budget a tranche (internal/modules/projects/numbers/tranche.go): con la scelta dell'organizzazione accesa il budget
// disponibile di un progetto è ciò che chi governa il budget ha sbloccato. Client di /projects/{ref}/tranches.
import { call, q } from "./";
import type { ReleaseCheck } from "./planMoney";
import type { Ref } from "./projectsApi";

/** Un importo sbloccato: quanto, perché, chi e quando. */
export type Tranche = { id: string; amount_cents: number; note: string; by: string | null; at: string };

export type Tranches = {
  project: Ref;
  currency: string;
  /** L'organizzazione ha scelto il budget a tranche. */
  enabled: boolean;
  /** Chi guarda vede gli importi del progetto; senza, il resto è vuoto. */
  can_see: boolean;
  /** I soldi si sbloccano a rate, nei periodi decisi da Finanza («Soldi del progetto», nella panoramica). */
  calendar: boolean;
  /** Chi guarda governa il budget e il progetto è aperto. */
  can_unlock: boolean;
  approved_cents: number | null;
  unlocked_cents: number;
  /** Somma delle quote assegnate alle parti. */
  assigned_cents: number;
  spent_cents: number;
  tranches: Tranche[];
  /** Ciò che chi sblocca legge prima di farlo; solo per chi può sbloccare. */
  check?: ReleaseCheck;
};

export const trancheKeys = {
  of: (ref: string) => ["project-tranches", ref] as const,
};

export const trancheApi = {
  get: (ref: string) => call<Tranches>("GET", `/projects/${q(ref)}/tranches`),
  unlock: (ref: string, amount_cents: number, note: string) =>
    call<Tranches>("POST", `/projects/${q(ref)}/tranches`, { amount_cents, note }),
};
