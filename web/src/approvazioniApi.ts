// Ritiro e sollecito delle richieste di approvazione (internal/api/approval_reassign.go; verifica di
// usabilità, B1 e G8): chi ha chiesto l'approvazione, il demand manager e il PMO la ritirano con una
// motivazione, o sollecitano chi deve decidere. Lo stesso comando vale per i budget e i trasferimenti.
import { call, type ApprovalRequest } from "./api";

const q = encodeURIComponent;

/** I campi della richiesta di approvazione aggiunti dal ritiro e dalla scadenza (approval.RequestView). */
export type ApprovalRequestMore = ApprovalRequest & {
  subject?: string;
  requested_by?: string | null;
  can_withdraw?: boolean;
  can_remind?: boolean;
  due_at?: string | null;
  overdue?: boolean;
  reminded_at?: string | null;
};

/** Una richiesta aperta vista da chi amministra l'iter (approval.OpenItem, engine/approval/ferme.go). */
export type OpenApproval = {
  request_id: string;
  element_id: string;
  element_key: string;
  title: string;
  stage: string;
  subject: string;
  amount_cents: number | null;
  requested_at: string;
  requested_by: string | null;
  due_at: string | null;
  reminded_at: string | null;
  waiting: string;
  deciders: number;
  why: "nobody" | "overdue" | "waiting";
  timesheet_member: string | null;
  timesheet_week: string | null;
};

export const approvazioniApi = {
  open: () => call<{ items: OpenApproval[] }>("GET", "/approvals/open"),
  withdraw: (requestId: string, reason: string) =>
    call<void>("POST", `/approvals/requests/${q(requestId)}/withdraw`, { reason }),
  /** Il sollecito risponde con i nomi di chi l'ha ricevuto (L8). */
  remind: (requestId: string) => call<{ to: string[] }>("POST", `/approvals/requests/${q(requestId)}/remind`),
};
