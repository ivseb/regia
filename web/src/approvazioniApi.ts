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

export const approvazioniApi = {
  withdraw: (requestId: string, reason: string) => call<void>("POST", `/approvals/requests/${q(requestId)}/withdraw`, { reason }),
  remind: (requestId: string) => call<void>("POST", `/approvals/requests/${q(requestId)}/remind`),
};
