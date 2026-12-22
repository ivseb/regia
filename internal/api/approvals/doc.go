// Package approvals serve le rotte delle approvazioni: le richieste (/api/v1/approvals/requests), i passi da decidere
// (/api/v1/approvals/steps), le politiche per fase, le deleghe di chi è assente
// (/api/v1/me/delegations) e le condizioni sui fatti. Ogni rotta richiede una sessione con
// organizzazione attiva; chi può decidere un passo lo stabilisce internal/engine/approval, che qui si
// limita a essere chiamato.
package approvals
