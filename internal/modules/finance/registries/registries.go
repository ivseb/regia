// Package registries tiene le anagrafiche di cui i budget e i costi hanno bisogno: categorie di costo, fonti di
// finanziamento, cambi e tariffe orarie. Le scrive chi gestisce la finanza.
package registries

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"regia/internal/engine"
	"regia/internal/platform/audit"
	"regia/internal/platform/rbac"
)

type categoryAudit struct {
	Nature   string `json:"nature"`
	Sourcing string `json:"sourcing"`
	Active   bool   `json:"active"`
}

type fundingSourceAudit struct {
	Name         string `json:"name"`
	Active       bool   `json:"active"`
	PreviousName string `json:"previous_name,omitempty"`
}

type exchangeRateAudit struct {
	Currency   string  `json:"currency"`
	ValidOn    string  `json:"valid_on"`
	RateToBase float64 `json:"rate_to_base"`
}

type rateAudit struct {
	MemberID  *string `json:"member_id"`
	RoleKey   *string `json:"role_key"`
	ValidFrom string  `json:"valid_from"`
	ValidTo   *string `json:"valid_to"`
}

type rateDeleteAudit struct {
	MemberID *string `json:"member_id"`
	RoleKey  *string `json:"role_key"`
}

func requireRead(a engine.Actor) error {
	if !a.Has(rbac.FinanceRead) {
		return engine.ErrForbidden
	}
	return nil
}

func requireWrite(a engine.Actor) error {
	if !a.Has(rbac.FinanceWrite) {
		return engine.ErrForbidden
	}
	return nil
}

func isUnique(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

func record(ctx context.Context, tx pgx.Tx, a engine.Actor, action, entity, id string, payload any) error {
	return audit.AppendPayload(ctx, tx, audit.Event{Action: action, EntityType: entity, EntityID: id, ActorAccountID: a.AccountID,
		ActorMemberID: a.MemberID, IP: a.IP}, payload)
}
