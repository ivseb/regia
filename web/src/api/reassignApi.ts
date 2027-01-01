// Riassegnazione di un passo di approvazione fermo (internal/api/approvals/approval_reassign.go): chi amministra
// l'iter sposta un passo aperto su una persona precisa, con una motivazione che resta nella storia.
import { call, q } from "./";

export const riassegnaApi = {
  reassign: (stepId: string, memberId: string, reason: string) =>
    call<void>("POST", `/approvals/steps/${q(stepId)}/reassign`, { member_id: memberId, reason }),
};
