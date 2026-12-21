package finance

// Struct e helper del budget: i contenuti del registro e delle notifiche hanno chiavi fisse e stanno in struct.
// Restano mappe solo i parametri di traduzione degli errori (engine.InvalidParams), le cui chiavi dipendono dal
// singolo messaggio.

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/platform/audit"
)

// audTyped scrive nel registro un evento con il contenuto in una struct: come aud, ma senza passare da una mappa.
func audTyped(ctx context.Context, tx pgx.Tx, a engine.Actor, action, entity, id string, payload any) error {
	return audit.AppendPayload(ctx, tx, audit.Event{Action: action, EntityType: entity, EntityID: id, ActorAccountID: a.AccountID,
		ActorMemberID: a.MemberID, IP: a.IP}, payload)
}

// allocTransferPayload è il contenuto del registro alla richiesta di un trasferimento tra stanziamenti.
type allocTransferPayload struct {
	From              string  `json:"from"`
	To                string  `json:"to"`
	AmountCents       int64   `json:"amount_cents"`
	ApprovalKind      string  `json:"approval_kind"`
	ApprovalRequestID *string `json:"approval_request_id,omitempty"`
}

// budgetTransferPayload è il contenuto del registro alla richiesta di un trasferimento tra righe di budget; del
// motivo resta solo l'impronta.
type budgetTransferPayload struct {
	FromLineID        string  `json:"from_line_id"`
	ToLineID          string  `json:"to_line_id"`
	AmountCents       int64   `json:"amount_cents"`
	FromElementID     string  `json:"from_element_id"`
	ToElementID       string  `json:"to_element_id"`
	ReasonSHA256      string  `json:"reason_sha256"`
	ApprovalRequestID *string `json:"approval_request_id,omitempty"`
}

// closureSummary è il riepilogo salvato con la chiusura del periodo.
type closureSummary struct {
	ReturnCents int64         `json:"return_cents"`
	CarryCents  int64         `json:"carry_cents"`
	LapseCents  int64         `json:"lapse_cents"`
	Lines       []ClosureLine `json:"lines"`
}

// periodCloseAudit è il contenuto del registro alla chiusura del periodo.
type periodCloseAudit struct {
	ClosureID   string `json:"closure_id"`
	ReturnCents int64  `json:"return_cents"`
	CarryCents  int64  `json:"carry_cents"`
	LapseCents  int64  `json:"lapse_cents"`
}
