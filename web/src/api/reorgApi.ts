// Client delle riorganizzazioni dell'albero e della storia degli accessi (internal/api/reorg/reorg.go).
import { call, q } from "../http";

export type ReorgMove = {
  unit_id: string;
  unit_name?: string;
  new_parent_id: string | null;
  new_parent_name?: string;
  close: boolean;
};

export type ReorgStatus = "draft" | "scheduled" | "applied" | "cancelled";

export type Reorg = {
  id: string;
  title: string;
  note: string;
  effective_on: string;
  status: ReorgStatus;
  created_by: string;
  created_at: string;
  applied_at: string | null;
  /** Perché alla sua data non si è potuta applicare: resta programmata e Regia riprova. */
  failure: { at: string; code: string; detail: string } | null;
  moves: ReorgMove[];
};

export type ReorgInput = { title: string; note: string; effective_on: string; moves: ReorgMove[] };

export type PersonChange = {
  member_id: string;
  name: string;
  gains_read: string[];
  loses_read: string[];
  gains_write: string[];
  loses_write: string[];
};

export type ReorgPreview = { people: PersonChange[]; elements: number; open_steps: number };

export type ViewerReason = {
  kind: "org_role" | "assignment" | "manager" | "membership" | "element" | "share" | "reporter" | "assignee";
  unit?: string;
  role?: string;
};

export type ViewersAt = {
  at: string;
  unit: string;
  open_to_internal: boolean;
  confidential: boolean;
  viewers: { member_id: string; name: string; reasons: ViewerReason[] }[];
};

export const reorgApi = {
  list: () => call<{ items: Reorg[] }>("GET", "/org/reorgs"),
  create: (input: ReorgInput) => call<{ id: string }>("POST", "/org/reorgs", input),
  update: (id: string, input: ReorgInput) => call<{ id: string }>("PUT", `/org/reorgs/${q(id)}`, input),
  preview: (id: string) => call<ReorgPreview>("GET", `/org/reorgs/${q(id)}/preview`),
  schedule: (id: string) => call<{ status: "scheduled" | "applied" }>("POST", `/org/reorgs/${q(id)}/schedule`),
  cancel: (id: string) => call<void>("POST", `/org/reorgs/${q(id)}/cancel`),
  viewersAt: (ref: string, at: string) => call<ViewersAt>("GET", `/elements/${q(ref)}/viewers-at?at=${q(at)}`),
};
