// Documenti da scrivere dal portale (internal/api/portale_documenti.go): chi il piano documentale indica come autore
// scrive la sola pagina del suo documento, senza leggere lo spazio dei documenti.
import { call } from "./api";
import type { Lock, VersionView } from "./knowledgeApi";

const q = encodeURIComponent;
const B = "/portal/documents";

export type AuthorDoc = {
  deliverable_id: string;
  key: string;
  title: string;
  name: string;
  project: { key: string; title: string };
  phase: string;
  status: "pending" | "delivered" | "accepted";
  state: string;
  state_category: string;
  controlled: boolean;
  version: number;
  approved_version: number | null;
  approvers: string[];
  updated_at: string;
};

export type ReviewStep = {
  approver: string;
  decision: string;
  comment: string | null;
  decided_by: string | null;
  decided_at: string | null;
};

export type AuthorPage = {
  page_id: string;
  doc: AuthorDoc;
  body: string;
  element_version: number;
  lock: Lock | null;
  approved: VersionView | null;
  reviewers: { id: string; name: string }[];
  can_edit: boolean;
  can_send: boolean;
  blocked: string[];
  can_complete: boolean;
  last_review: {
    id: string;
    status: string;
    requested_at: string;
    steps: ReviewStep[];
    /** Sollecito e ritiro per chi ha mandato il documento in revisione (L9). */
    due_at: string | null;
    overdue: boolean;
    reminded_at: string | null;
    can_remind: boolean;
    can_withdraw: boolean;
  } | null;
};

export const portaleDocumentiApi = {
  list: () => call<{ items: AuthorDoc[] }>("GET", B),
  get: (key: string) => call<AuthorPage>("GET", `${B}/${q(key)}`),
  save: (key: string, s: { body: string; note?: string; base_version: number }) =>
    call<AuthorPage>("PUT", `${B}/${q(key)}`, s),
  lock: (key: string, force = false) =>
    call<{ lock: Lock | null; taken: boolean }>("POST", `${B}/${q(key)}/lock${force ? "?force=true" : ""}`),
  review: (key: string, comment: string) => call<AuthorPage>("POST", `${B}/${q(key)}/review`, { comment }),
  complete: (key: string) => call<AuthorPage>("POST", `${B}/${q(key)}/complete`),
  /** Rilascio del blocco anche quando si chiude la scheda (fetch keepalive). */
  unlockKeepalive: (key: string) =>
    void fetch(`/api/v1${B}/${q(key)}/lock`, { method: "DELETE", credentials: "same-origin", keepalive: true }).catch(
      () => undefined,
    ),
};
