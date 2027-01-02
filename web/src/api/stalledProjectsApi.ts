// Parti del progetto ferme a un cancello di fase (internal/modules/projects/gates/parts_stalled.go, internal/api/projects/projects_stalled.go).
import { call } from "./";
import { projectKeys } from "./projectsApi";

export type HeldParts = {
  /** La fase del cancello che ferma le parti; vuota se nessuna è ferma. */
  phase: string;
  status: "open" | "pending" | "rejected" | "";
  /** Work package non ancora avviati che il cancello ferma, e quanti di questi l'area ha già accettato. */
  held: number;
  accepted: number;
  /** Il progetto è in esecuzione. */
  running: boolean;
  /** Chi guarda può chiedere l'approvazione del cancello. */
  can_ask: boolean;
  /** Il cancello non chiede firme e si apre da solo. */
  automatic?: boolean;
};

export const stalledProjectsApi = {
  held: (ref: string) => call<HeldParts>("GET", `/projects/${encodeURIComponent(ref)}/held-parts`),
};

/** Sotto la chiave del piano: ciò che rinfresca il piano (cancello chiesto o approvato, voce avviata) rinfresca anche questo. */
export const heldKey = (ref: string) => [...projectKeys.plan(ref), "held"] as const;
