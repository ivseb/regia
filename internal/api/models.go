package api

import (
	"context"
	"io"
	"log/slog"

	pgx "github.com/jackc/pgx/v5"

	setuphttp "regia/internal/api/setup"
	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/architecture"
	"regia/internal/modules/changemodel"
	"regia/internal/modules/demand"
	"regia/internal/modules/governance"
	"regia/internal/modules/reviews"
)

// cliServer è un server senza rete né database, con i soli servizi dei moduli sullo stesso motore: serve a
// «regia tenant apply-model», che deve chiamare gli stessi servizi del server vero.
func cliServer() *setuphttp.Server {
	eng := engine.New()
	ap := approval.Register(eng)
	s := New(shared.Options{Engine: eng, Approvals: ap, Demand: demand.Register(eng, ap), Arch: architecture.Register(eng),
		Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Version: "cli"})
	// Governance e modelli di change nascono con le rotte del server HTTP: qui si creano a parte.
	if s.GovernanceService == nil {
		s.GovernanceService = governance.New(s.Engine, s.Approvals)
	}
	if s.ChangeModel == nil {
		s.ChangeModel = changemodel.Register(s.Engine, s.Approvals, s.GovernanceService)
	}
	return &setuphttp.Server{State: s.State}
}

// ApplyModel applica un modello per tipo di azienda a un'organizzazione che esiste già, da riga di
// comando («regia tenant apply-model»). Le Provision ricevono l'amministratore (responsabile dei team
// nuovi, come «tenant provision»); le nuove versioni dei processi e l'audit sono dell'attore di sistema.
// Dice cosa ha fatto il modello snello (nil per gli altri). I modelli con i passi (persona sola) si
// applicano solo dal primo avvio guidato.
func ApplyModel(ctx context.Context, tx pgx.Tx, adminMemberID, key string) (*reviews.LeanResult, error) {
	res, err := ApplyModelFull(ctx, tx, adminMemberID, key)
	if err != nil || res == nil {
		return nil, err
	}
	return res.Lean, nil
}

// ApplyModelFull prepara i servizi della riga di comando solo dopo la validazione del modello.
func ApplyModelFull(ctx context.Context, tx pgx.Tx, adminMemberID, key string) (*ModelResult, error) {
	return setuphttp.ApplyModelFull(ctx, tx, adminMemberID, key, cliServer)
}
