package process

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/automation"
	"regia/internal/engine/core"
	"regia/internal/engine/internal/elementsql"
	"regia/internal/engine/internal/processsql"
	"regia/internal/platform/db"
	"regia/internal/platform/telemetry"
)

// ActivateDue porta in vigore le versioni programmate la cui data è arrivata: la precedente diventa
// deprecata e le richieste dei gruppi «auto» migrano (con storia e audit). È idempotente: una versione
// già attivata non è più «programmata». Restituisce quante versioni sono entrate in vigore.
func (s *Service) ActivateDue(ctx context.Context, tx pgx.Tx) (int, error) {
	q := elementsql.New(tx)
	list, err := q.ListDueVersions(ctx)
	if err != nil || len(list) == 0 {
		return 0, err
	}
	sys := core.Actor{Permissions: []string{"*"}}
	for _, d := range list {
		if err := q.SupersedePublishedVersions(ctx, elementsql.SupersedePublishedVersionsParams{ProcessID: d.ProcessID, DeprecatedAt: d.EffectiveFrom}); err != nil {
			return 0, err
		}
		if err := q.PublishVersion(ctx, d.ID); err != nil {
			return 0, err
		}
		if err := processsql.New(tx).TouchProcessDefinition(ctx, d.ProcessID); err != nil {
			return 0, err
		}
		if err := AuditProcess(ctx, tx, sys, "process.activate", d.ProcessID, map[string]any{"version": int(d.Number), "version_id": d.ID}); err != nil {
			return 0, err
		}
		changes, err := draftChanges(ctx, tx, d.ID)
		if err != nil {
			return 0, err
		}
		if err := s.enterForce(ctx, tx, sys, d.ProcessID, d.TypeID, changes); err != nil {
			return 0, err
		}
		if len(d.Transition) > 0 {
			var rule TransitionRule
			if err := json.Unmarshal(d.Transition, &rule); err != nil {
				return 0, err
			}
			if _, err := s.ApplyTransition(ctx, tx, sys, d.ProcessID, d.TypeID, d.ID, int(d.Number), rule); err != nil {
				return 0, err
			}
		}
	}
	return len(list), nil
}

// RunVersions porta in vigore le versioni programmate a intervalli, finché ctx non è chiuso.
func (s *Service) RunVersions(ctx context.Context, d *db.DB, interval time.Duration, log *slog.Logger) {
	if interval <= 0 {
		interval = time.Minute
	}
	run := func() {
		finish := telemetry.Job(ctx, "versions")
		n, err := s.ActivateAllDue(ctx, d)
		finish(n, err)
		if err != nil {
			log.Warn("entrata in vigore delle versioni dei processi", "error", err)
		} else if n > 0 {
			log.Info("versioni dei processi entrate in vigore", "count", n)
		}
	}
	run()
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			run()
		}
	}
}

// ActivateAllDue controlla i tenant che hanno una versione la cui data è arrivata. Solo l'elenco
// passa dal ruolo di piattaforma.
func (s *Service) ActivateAllDue(ctx context.Context, d *db.DB) (int, error) {
	tenants, err := elementsql.New(d.Owner).ListTenantsWithDueVersions(ctx)
	if err != nil {
		return 0, err
	}
	total := 0
	var errs []error
	for _, t := range tenants {
		err := d.InTenant(ctx, t, db.TenantOpts{}, func(tx pgx.Tx) error {
			n, err := s.ActivateDue(ctx, tx)
			total += n
			return err
		})
		if err != nil {
			errs = append(errs, err)
		}
	}
	return total, errors.Join(errs...)
}

// InForcePatch cambia le date di una versione già pubblicata.
type InForcePatch struct {
	From    *time.Time // solo per una versione programmata
	To      *time.Time
	ClearTo bool
}

// InForceSet cambia la data di entrata in vigore di una versione programmata e la data di fine di una
// versione pubblicata (il contenuto resta immutabile).
func (s *Service) InForceSet(ctx context.Context, tx pgx.Tx, actor core.Actor, ref string, number int, p InForcePatch) (*ProcessInfo, error) {
	if err := automation.RequireProcess(ctx, tx, actor, ref); err != nil {
		return nil, err
	}
	id, _, err := automation.ResolveProcess(ctx, tx, ref)
	if err != nil {
		return nil, err
	}
	q := elementsql.New(tx)
	ver, err := lockVersionByNumber(ctx, q, id, number)
	vid, status, to := ver.ID, ver.Status, ver.EffectiveTo
	var from time.Time
	if ver.EffectiveFrom != nil {
		from = *ver.EffectiveFrom
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, core.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if status == "draft" {
		return nil, core.Invalid("number", "la bozza non ha date: si impostano pubblicando")
	}
	if p.From != nil {
		if status != "scheduled" {
			return nil, core.Invalid("effective_from", "l'entrata in vigore si cambia solo prima che arrivi")
		}
		now, err := q.DatabaseNow(ctx)
		if err != nil {
			return nil, err
		}
		if !p.From.After(now) {
			return nil, core.Invalid("effective_from", "la nuova data deve essere futura")
		}
		from = *p.From
	}
	if p.To != nil {
		to = p.To
	}
	if p.ClearTo {
		to = nil
	}
	if to != nil && !to.After(from) {
		return nil, core.Invalid("effective_to", "la data di fine deve essere dopo quella di entrata in vigore")
	}
	if err := q.SetVersionValidity(ctx, elementsql.SetVersionValidityParams{ID: vid, EffectiveFrom: &from, EffectiveTo: to}); err != nil {
		return nil, err
	}
	if err := AuditProcess(ctx, tx, actor, "process.validity", id, map[string]any{"version": number, "effective_from": from, "effective_to": to}); err != nil {
		return nil, err
	}
	return s.GetProcess(ctx, tx, actor, id)
}
