package automation

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/config"
	"regia/internal/engine/core"
	"regia/internal/engine/internal/processsql"
)

// RequireProcess: l'attore configura il processo indicato (chiave o id). Lo può fare chi ha
// process.admin o è amministratore, e il responsabile di quel processo (persona o gruppo) o di
// tutti i processi (incarichi di gestore). Un processo che non esiste lo dice chi ha poteri su tutto;
// agli altri risponde «non consentito», per non rivelare cosa c'è.
func RequireProcess(ctx context.Context, tx pgx.Tx, a core.Actor, ref string) error {
	if a.Has(config.PermProcessAdmin) || a.Has("tenant.admin") {
		return nil
	}
	c, err := config.LoadConfigScope(ctx, tx, a)
	if err != nil {
		return err
	}
	if c.OwnsArea(config.AreaProcesses) {
		return nil
	}
	if !c.HasAny(config.AreaProcesses) {
		return core.ErrForbidden
	}
	key, err := processsql.New(tx).ProcessKeyByRef(ctx, ref)
	if errors.Is(err, pgx.ErrNoRows) {
		return core.ErrForbidden
	}
	if err != nil {
		return err
	}
	if !c.Can(config.AreaProcesses, config.KindProcess, key) {
		return core.ErrForbidden
	}
	return nil
}

// RequireProcessArea: l'attore configura tutti i processi (per crearne di nuovi).
func RequireProcessArea(ctx context.Context, tx pgx.Tx, a core.Actor) error {
	return config.RequireConfigure(ctx, tx, a, config.AreaProcesses, "", "")
}

// RequireProcessAny: l'attore ha almeno una delega sui processi (per leggere gli elenchi e il
// catalogo dell'editor).
func RequireProcessAny(ctx context.Context, tx pgx.Tx, a core.Actor) error {
	_, err := config.RequireAnyConfigure(ctx, tx, a, config.AreaProcesses)
	return err
}

// ResolveProcess accetta l'id o la chiave del processo.
func ResolveProcess(ctx context.Context, tx pgx.Tx, ref string) (id, typeID string, err error) {
	row, err := processsql.New(tx).ResolveProcess(ctx, ref)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", core.ErrNotFound
	}
	return row.ID, row.TypeID, err
}
