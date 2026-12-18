//go:build devtools

package main

import (
	"context"
	"flag"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/architecture"
	"regia/internal/modules/devsecops"
	"regia/internal/modules/devsecops/scenarios"
	"regia/internal/platform/config"
	"regia/internal/platform/tenant"
)

// cmdDevScenarios carica in un'organizzazione d'esempio gli scenari DevSecOps, con le date contate da oggi. Si può
// rifare quando si vuole: svuota e ricarica. Rifiuta un'organizzazione che ha servizi suoi.
func cmdDevScenarios(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("dev scenari", flag.ContinueOnError)
	slug := fs.String("slug", "esempio", "identificativo dell'organizzazione d'esempio")
	cfg, err := config.Load(fs, args)
	if err != nil {
		return err
	}
	rt, err := start(ctx, cfg, newLogger(cfg))
	if err != nil {
		return err
	}
	defer rt.close()
	eng := engine.New()
	arch, dso := architecture.Register(eng), devsecops.Register(eng, nil)
	return tenant.Apply(ctx, rt.db, *slug, func(tx pgx.Tx, admin string) error {
		n, err := scenarios.Load(ctx, tx, dso, arch, admin, time.Now())
		if err == nil {
			fmt.Printf("Scenari DevSecOps caricati in %s: %d eventi\n", *slug, n)
		}
		return err
	})
}
