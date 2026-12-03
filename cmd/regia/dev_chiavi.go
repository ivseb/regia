package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/platform/config"
	"regia/internal/platform/tenant"
)

// cmdDevChiaviPrecedenti (regia dev chiavi-precedenti, solo sviluppo) fa sembrare gli elementi di
// alcuni tipi nati prima della numerazione per tipo (migrazione 0230): tolto il prefisso, rimessa
// la chiave dello spazio e riapplicato il prefisso con la stessa funzione della migrazione. Le
// chiavi di oggi restano quelle (stesso ordine di creazione), la chiave dello spazio va fra gli
// alias. Serve ai dati demo e all'e2e chiavi-per-tipo: un indirizzo con la chiave di prima porta
// alla nuova. Si può eseguire con il server avviato (si collega al Postgres incluso).
func cmdDevChiaviPrecedenti(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("dev chiavi-precedenti", flag.ContinueOnError)
	slug := fs.String("slug", "demo", "identificativo del tenant")
	types := fs.String("types", "work_package,impact", "tipi da simulare, separati da virgole (solo tipi con il prefisso fisso)")
	cfg, err := config.Load(fs, args)
	if err != nil {
		return err
	}
	var keys []string
	for _, k := range strings.Split(*types, ",") {
		k = strings.TrimSpace(k)
		if k == "" {
			continue
		}
		if engine.RefPrefixes[k] == "" {
			return fmt.Errorf("il tipo %q non ha un prefisso fisso", k)
		}
		keys = append(keys, k)
	}
	if len(keys) == 0 {
		return errors.New("uso: regia dev chiavi-precedenti --slug demo --types work_package,impact")
	}
	rt, err := start(ctx, cfg, newLogger(cfg))
	if err != nil {
		return err
	}
	defer rt.close()
	return tenant.Apply(ctx, rt.db, *slug, func(tx pgx.Tx, _ string) error {
		for _, k := range keys {
			var typeID string
			if err := tx.QueryRow(ctx, `select id::text from element_types where key = $1`, k).Scan(&typeID); err != nil {
				return fmt.Errorf("tipo %s: %w", k, err)
			}
			// Come prima della migrazione: chiave dello spazio, nessun alias, nessun contatore.
			for _, q := range []string{
				`select set_config('app.import', 'on', true)`,
				`delete from element_key_aliases where element_id in (select id from elements where type_id = $1)`,
				`update elements e set ref = s.key || '-' || e.number from spaces s
					where s.tenant_id = e.tenant_id and s.id = e.space_id and e.type_id = $1 and e.number is not null`,
				`delete from element_ref_counters where type_id = $1`,
				`update element_types set ref_prefix = null where id = $1`,
			} {
				var err error
				if strings.Contains(q, "$1") {
					_, err = tx.Exec(ctx, q, typeID)
				} else {
					_, err = tx.Exec(ctx, q)
				}
				if err != nil {
					return err
				}
			}
			var n int
			if err := tx.QueryRow(ctx, `select element_type_apply_ref_prefix(app_tenant(), $1::uuid, $2)`, typeID, engine.RefPrefixes[k]).Scan(&n); err != nil {
				return err
			}
			fmt.Printf("Tipo %s: %d elementi con la chiave di prima fra gli alias\n", k, n)
		}
		return nil
	})
}
