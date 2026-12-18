// Budget a tranche (internal/modules/projects/tranche.go): con la scelta dell'organizzazione accesa il budget
// disponibile di un progetto è ciò che chi governa il budget ha sbloccato. Client di /projects/{ref}/tranches.
import { call } from "./api";
import type { Ref } from "./projectsApi";

const q = encodeURIComponent;

/** Un importo sbloccato: quanto, perché, chi e quando. */
export type Tranche = { id: string; amount_cents: number; note: string; by: string | null; at: string };

export type Tranches = {
  project: Ref;
  currency: string;
  /** L'organizzazione ha scelto il budget a tranche. */
  enabled: boolean;
  /** Chi guarda vede gli importi del progetto; senza, il resto è vuoto. */
  can_see: boolean;
  /** Chi guarda governa il budget e il progetto è aperto. */
  can_unlock: boolean;
  approved_cents: number | null;
  unlocked_cents: number;
  /** Somma delle quote assegnate alle parti. */
  assigned_cents: number;
  tranches: Tranche[];
};

export const trancheKeys = {
  of: (ref: string) => ["project-tranches", ref] as const,
};

export const trancheApi = {
  get: (ref: string) => call<Tranches>("GET", `/projects/${q(ref)}/tranches`),
  unlock: (ref: string, amount_cents: number, note: string) =>
    call<Tranches>("POST", `/projects/${q(ref)}/tranches`, { amount_cents, note }),
};
