package ops

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/internal/opssql"
	"regia/internal/modules/devsecops/plan"
	"regia/internal/modules/devsecops/vulns"
	"regia/internal/platform/sqlval"
)

// ---------------------------------------------------------------------------
// Stato dell'esecuzione: dal CI e dai resoconti delle correzioni

// OpsStatusInput è lo stato che il CI manda per una richiesta.
type OpsStatusInput struct {
	Status string `json:"status"` // running, succeeded, failed
	URL    string `json:"url"`
	Detail string `json:"detail"`
}

// ReportStatus aggiorna lo stato di una richiesta avviata (rotta del CI, devsecops.write).
// Uno stato finale non cambia più; ripetere lo stesso stato non fa nulla.
func (o *Ops) ReportStatus(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, in OpsStatusInput) (*OpItem, error) {
	st := strings.ToLower(strings.TrimSpace(in.Status))
	if st != "running" && st != "succeeded" && st != "failed" {
		return nil, engine.InvalidValue("status", "stato non valido (running, succeeded, failed)")
	}
	q := opssql.New(tx)
	locked, err := q.LockOpsRequest(ctx, strings.TrimSpace(ref))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if actor.OnlyApplication != "" && locked.ApplicationID != actor.OnlyApplication {
		return nil, engine.ErrNotFound
	}
	id, cur := locked.ID, locked.Status
	if cur != "running" && cur != "checking" {
		if cur == st {
			return o.item(ctx, tx, id)
		}
		return nil, engine.InvalidCode("validation.devsecops.ops_closed", "status", "la richiesta è già chiusa")
	}
	now := o.s.NowUTC()
	reason, fin := "", (*time.Time)(nil)
	if st != "running" {
		fin = &now
	}
	if st == "failed" {
		reason = "ci"
	}
	if err := q.ReportOpsStatus(ctx, opssql.ReportOpsStatusParams{ID: id, Status: st, Reason: reason, Detail: core.Clip(in.Detail, 2000),
		RunUrl: sqlval.OptionalString(strings.TrimSpace(vulns.CleanURL(in.URL))), At: now, FinishedAt: fin}); err != nil {
		return nil, err
	}
	if err := plan.PlanOpsAudit(ctx, tx, actor, "devsecops.ops_status", "ops_request", id, opsStatusPayload{Status: st, From: cur}); err != nil {
		return nil, err
	}
	return o.item(ctx, tx, id)
}

// LinkFixAttempt collega un resoconto del correttore alla richiesta che l'ha avviato: stesso
// servizio e ref (o ramo) uguale a quello passato al correttore. Il contratto del resoconto
// non cambia. La richiesta si chiude con l'esito del tentativo.
func LinkFixAttempt(ctx context.Context, tx pgx.Tx, serviceID, ref, branch, attemptID, attemptStatus string, at time.Time) error {
	refs := []string{strings.ToLower(ref)}
	if b := strings.ToLower(strings.TrimSpace(branch)); b != "" && b != refs[0] {
		refs = append(refs, b)
	}
	status := "succeeded"
	if attemptStatus == "failed" || attemptStatus == "abandoned" {
		status = "failed"
	}
	return opssql.New(tx).LinkOpsFixAttempt(ctx, opssql.LinkOpsFixAttemptParams{ServiceID: serviceID, Refs: refs, AttemptID: attemptID, Status: status, At: &at})
}
