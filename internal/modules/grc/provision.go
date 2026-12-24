package grc

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/grc/core"
	"regia/internal/modules/grc/internal/grcsql"
	"regia/internal/platform/db"
	"regia/internal/platform/telemetry"
)

var types = []struct{ key, name string }{
	{core.ControlType, "Controllo"},
	{core.EvidenceType, "Evidenza"},
}

var roles = []struct{ key, name string }{
	{core.RoleOwner, "Responsabile del controllo"},
	{core.RoleReviewer, "Compliance"},
}

// Provision configura il modulo in un tenant: spazio GRC, tipi "control" ed "evidence",
// ruoli sul controllo, gruppo Compliance, processo del controllo e impostazioni. Estende
// il ruolo Auditor con grc.read se è ancora quello di sistema. I cataloghi non si caricano
// qui: il tenant sceglie quali pacchetti di partenza importare. È idempotente.
func Provision(ctx context.Context, tx pgx.Tx, adminMemberID string) error {
	return provision(ctx, tx, adminMemberID, true)
}

// ProvisionBase è Provision senza il gruppo Compliance: i controlli nascono senza una regola che li affidi.
func ProvisionBase(ctx context.Context, tx pgx.Tx, adminMemberID string) error {
	return provision(ctx, tx, adminMemberID, false)
}

// ProvisionStructure aggiunge a un'organizzazione già pronta il gruppo Compliance e la regola che gli affida i controlli.
func ProvisionStructure(ctx context.Context, tx pgx.Tx, adminMemberID string) error {
	if err := grcsql.New(tx).ProvisionGroup(ctx, grcsql.ProvisionGroupParams{ID: db.NewID(), Name: core.GroupCompliance}); err != nil {
		return err
	}
	b, err := controlBundle()
	if err != nil {
		return err
	}
	return engine.New().AddGroupActions(ctx, tx, engine.Actor{MemberID: adminMemberID, Permissions: []string{"*"}}, b, "Gruppi che seguono i controlli")
}

func controlBundle() (*engine.Bundle, error) {
	raw, err := starters.ReadFile("starter/control_standard.json")
	if err != nil {
		return nil, err
	}
	b, err := engine.ParseBundle(raw)
	if err != nil {
		return nil, fmt.Errorf("control_standard.json: %w", err)
	}
	return b, nil
}

func provision(ctx context.Context, tx pgx.Tx, adminMemberID string, groups bool) error {
	q := grcsql.New(tx)
	if err := q.ProvisionSpace(ctx, grcsql.ProvisionSpaceParams{ID: db.NewID(), Key: core.SpaceKey, LeadID: &adminMemberID}); err != nil {
		return err
	}
	if err := provisionTypes(ctx, q); err != nil {
		return err
	}
	for _, r := range roles {
		if err := q.ProvisionRole(ctx, grcsql.ProvisionRoleParams{ID: db.NewID(), Key: &r.key, Name: r.name}); err != nil {
			return err
		}
		// Se la chiave esiste già come ruolo di sistema, il ruolo diventa assegnabile anche sugli elementi.
		if err := q.AllowRoleOnObjects(ctx, &r.key); err != nil {
			return err
		}
	}
	if groups {
		if err := q.ProvisionGroup(ctx, grcsql.ProvisionGroupParams{ID: db.NewID(), Name: core.GroupCompliance}); err != nil {
			return err
		}
	}
	if err := q.ProvisionSettings(ctx); err != nil {
		return err
	}
	// Auditor: grc.read in più, solo se il ruolo ha ancora i permessi di sistema.
	if err := q.ExtendAuditorRole(ctx); err != nil {
		return err
	}
	b, err := controlBundle()
	if err != nil {
		return err
	}
	if !groups {
		engine.WithoutGroupActions(b.Definition)
	}
	has, err := q.ControlProcessExists(ctx, b.Type)
	if err != nil {
		return err
	}
	if !has {
		actor := engine.Actor{MemberID: adminMemberID, Permissions: []string{"*"}}
		if _, problems, err := engine.New().Import(ctx, tx, actor, b, true); err != nil {
			return fmt.Errorf("processo del controllo: %w %v", err, problems)
		}
	}
	return nil
}

// provisionTypes crea i tipi di elemento del modulo e li abilita nello spazio GRC.
func provisionTypes(ctx context.Context, q *grcsql.Queries) error {
	for _, t := range types {
		typeID, err := q.ElementTypeID(ctx, t.key)
		if errors.Is(err, pgx.ErrNoRows) {
			typeID = db.NewID()
			err = q.ProvisionElementType(ctx, grcsql.ProvisionElementTypeParams{ID: typeID, Key: t.key, Name: t.name})
		}
		if err != nil {
			return err
		}
		if err := q.ProvisionSpaceType(ctx, grcsql.ProvisionSpaceTypeParams{TypeID: typeID, SpaceKey: core.SpaceKey}); err != nil {
			return err
		}
	}
	return nil
}

// RunRecompute ricalcola ogni intervallo l'applicabilità delle regole nei tenant che ne
// hanno: i fatti delle applicazioni (criticità, funzione critica, dati) cambiano nel tempo.
func (s *Service) RunRecompute(ctx context.Context, d *db.DB, interval time.Duration, log *slog.Logger) {
	if interval <= 0 {
		interval = time.Hour
	}
	run := func() {
		finish := telemetry.Job(ctx, "grc_applicability")
		total := 0
		var failed error
		defer func() { finish(total, failed) }()
		tenants, err := grcsql.New(d.Owner).RecomputeTenants(ctx)
		if err != nil {
			failed = err
			log.Warn("applicabilità della conformità", "error", err)
			return
		}
		for _, t := range tenants {
			count := 0
			if err := d.InTenant(ctx, t, db.TenantOpts{}, func(tx pgx.Tx) error {
				rep, err := s.Recompute(ctx, tx, engine.Actor{})
				if err == nil {
					count = rep.Rows
				}
				return err
			}); err != nil {
				failed = err
				log.Warn("applicabilità della conformità", "tenant", t, "error", err)
			} else {
				total += count
			}
		}
	}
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
