// Client della separazione dei compiti sui ruoli (internal/api/admin/admin_separation.go, assignments.go): la regola
// dell'organizzazione, i ruoli incompatibili di ciascun ruolo e l'anteprima di un incarico.
import { call, q } from "../http";
import type { AssignmentInput } from "./assignmentsApi";

export type SeparationMode = "warn" | "block";

export type SeparationWarning = {
  code: "incompatible_roles";
  params: { member: string; member_id: string; role: string; other: string };
};

export type AssignmentCheck = {
  warnings: SeparationWarning[];
  blocked: boolean;
  can_override: boolean;
  mode: SeparationMode;
  /** Cosa cambia: oggetti nell'ambito, quanti in più da leggere o modificare, persone coinvolte. */
  impact: { elements: number; new_read: number; new_write: number; people: number };
};

export type SeparationRules = {
  mode: SeparationMode;
  pairs: [string, string][];
  /** Chi apre una richiesta può esserne lo sponsor e approvarla: di partenza no. */
  opener_may_sign: boolean;
};

export const separationApi = {
  get: () => call<SeparationRules>("GET", "/admin/role-separation"),
  setOpenerMaySign: (allowed: boolean) => call<void>("PUT", "/admin/role-separation", { opener_may_sign: allowed }),
  setMode: (mode: SeparationMode) => call<void>("PUT", "/admin/role-separation", { mode }),
  setIncompatible: (role: string, role_ids: string[]) =>
    call<void>("PUT", `/admin/roles/${q(role)}/incompatible`, { role_ids }),
  recompute: (step: string, reason: string) =>
    call<void>("POST", `/approvals/steps/${q(step)}/recompute-signers`, { reason }),
  preview: (unit: string, input: AssignmentInput) =>
    call<AssignmentCheck>("POST", `/org/units/${q(unit)}/assignments/preview`, input),
};
