package db

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"regia/internal/platform/config"
	"regia/internal/platform/telemetry"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// DB tiene due pool separati:
//   - App: ruolo applicativo, senza BYPASSRLS; la RLS vale sempre.
//   - Owner: ruolo di piattaforma (migrazioni, creazione tenant, verifica audit, job).
type DB struct {
	App               *pgxpool.Pool
	Owner             *pgxpool.Pool
	limitAcquisitions bool
}

// Open apre i due pool (piattaforma con ownerURL, applicativo con appURL) con i limiti di default.
func Open(ctx context.Context, ownerURL, appURL string) (*DB, error) {
	return OpenConfigured(ctx, ownerURL, appURL, config.DatabaseDefaults())
}

// OpenConfigured mantiene distinti i limiti di piattaforma da quelli delle richieste.
func OpenConfigured(ctx context.Context, ownerURL, appURL string, options config.Database) (*DB, error) {
	owner, err := NewOwnerPool(ctx, ownerURL, options)
	if err != nil {
		return nil, fmt.Errorf("pool di piattaforma: %w", err)
	}
	app, err := newPool(ctx, appURL, options.PoolSize, options, "app")
	if err != nil {
		owner.Close()
		return nil, fmt.Errorf("pool applicativo: %w", err)
	}
	return &DB{App: app, Owner: owner, limitAcquisitions: options.AcquireTimeout > 0}, nil
}

// NewOwnerPool serve ai controlli e alle migrazioni che precedono il primo accesso applicativo.
func NewOwnerPool(ctx context.Context, url string, options config.Database) (*pgxpool.Pool, error) {
	return newPool(ctx, url, options.OwnerPoolSize, options, "owner")
}

func newPool(ctx context.Context, url string, maxConns int32, options config.Database, pool string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, err
	}
	if maxConns > 0 {
		cfg.MaxConns = maxConns
		if cfg.MinConns > maxConns || cfg.MinIdleConns > maxConns {
			return nil, errors.New("il minimo del pool nell’URL supera il massimo configurato")
		}
	}
	// Descrizioni delle istruzioni preparate per connessione: 512 di default, con le query
	// dinamiche del linguaggio di ricerca e 8 connessioni arrivano a molti MB di heap.
	cfg.ConnConfig.StatementCacheCapacity = 128
	cfg.ConnConfig.Tracer = telemetry.PoolTracer(ctx, pool)
	cfg.AfterConnect = registerUUIDStrings
	cfg.ConnConfig.RuntimeParams["application_name"] = "regia"
	// Nessuna query applicativa deve durare più di così (vicini rumorosi).
	params := cfg.ConnConfig.RuntimeParams
	params["statement_timeout"] = strconv.FormatInt(options.StatementTimeout.Milliseconds(), 10)
	params["idle_in_transaction_session_timeout"] = strconv.FormatInt(options.IdleTransactionTimeout.Milliseconds(), 10)
	if options.LockTimeout > 0 {
		params["lock_timeout"] = strconv.FormatInt(options.LockTimeout.Milliseconds(), 10)
	}
	if options.ConnectTimeout > 0 {
		cfg.ConnConfig.ConnectTimeout = options.ConnectTimeout
	}
	if options.AcquireTimeout > 0 {
		limitAcquisition(cfg, options.AcquireTimeout)
	}
	return pgxpool.NewWithConfig(ctx, cfg)
}

// Close chiude i due pool, quello applicativo e quello di piattaforma; si chiama una volta all'arresto.
func (d *DB) Close() {
	d.App.Close()
	d.Owner.Close()
}

// Ping verifica entrambi i pool (readiness).
func (d *DB) Ping(ctx context.Context) error {
	if err := d.App.Ping(ctx); err != nil {
		return err
	}
	return d.Owner.Ping(ctx)
}

// TenantOpts sono le impostazioni di sicurezza della transazione.
type TenantOpts struct {
	// Finance apre le tabelle riservate a finanza e PMO (tariffe, voci di costo).
	// Va impostato solo dopo il controllo applicativo del permesso.
	Finance bool
	// ReadOnly apre una transazione in sola lettura.
	ReadOnly bool
	// Member è il membro che agisce (app.member_id): la RLS lo usa per la visibilità degli
	// stanziamenti per area. Senza, chi non è finanza non vede nessun importo di stanziamento.
	Member string
}

// ErrNoTenant è restituito quando si prova ad aprire una transazione senza tenant.
var ErrNoTenant = errors.New("nessun tenant nella transazione")

// InTenant esegue fn in una transazione legata al tenant: set_config(..., true)
// vale solo per la transazione, quindi è sicuro con il pool.
func (d *DB) InTenant(ctx context.Context, tenantID string, o TenantOpts, fn func(pgx.Tx) error) error {
	if tenantID == "" {
		return ErrNoTenant
	}
	access := pgx.ReadWrite
	if o.ReadOnly || preview(ctx) {
		access = pgx.ReadOnly
	}
	return pgx.BeginTxFunc(ctx, d.App, pgx.TxOptions{AccessMode: access}, func(tx pgx.Tx) error {
		finance := "off"
		if o.Finance {
			finance = "on"
		}
		// app.viewer: la persona per cui si legge (riservatezza della richiesta, migrazione 0167).
		// Viene dal contesto della richiesta; il lavoro per conto di una persona la passa in Member.
		viewer := ViewerOf(ctx)
		if viewer == "" {
			viewer = o.Member
		}
		if _, err := tx.Exec(ctx,
			"select set_config('app.tenant_id', $1, true), set_config('app.finance', $2, true), set_config('app.member_id', $3, true), set_config('app.viewer', $4, true)",
			tenantID, finance, o.Member, viewer); err != nil {
			return err
		}
		if access == pgx.ReadWrite {
			if err := verifyWrite(ctx, tx, tenantID); err != nil {
				return err
			}
		}
		if scope, ok := ctx.Value(scopeKey{}).(scopeSelection); ok {
			if _, err := tx.Exec(ctx, `select set_config('app.scope_focus',scope_context($1,$2,$3)::text,true)`, scope.ID, viewer, scope.Admin); err != nil {
				return err
			}
		}
		return fn(tx)
	})
}

// Global esegue fn in una transazione del ruolo applicativo senza tenant:
// solo le tabelle globali (account, sessioni) e le funzioni dedicate sono raggiungibili.
func (d *DB) Global(ctx context.Context, fn func(pgx.Tx) error) error {
	opts := pgx.TxOptions{}
	if preview(ctx) {
		opts.AccessMode = pgx.ReadOnly
	}
	return pgx.BeginTxFunc(ctx, d.App, opts, fn)
}

type previewKey struct{}

// WithPreview protegge anche da scritture implicite eseguite durante una lettura.
func WithPreview(ctx context.Context) context.Context {
	return context.WithValue(ctx, previewKey{}, true)
}

func preview(ctx context.Context) bool {
	return ctx.Value(previewKey{}) == true
}

type viewerKey struct{}

// WithViewer annota nel contesto la persona (membro) che sta guardando: le transazioni aperte
// con questo contesto filtrano le richieste riservate che non vede (conf_viewer_ok).
func WithViewer(ctx context.Context, memberID string) context.Context {
	return context.WithValue(ctx, viewerKey{}, memberID)
}

// ViewerOf è la persona annotata da WithViewer ("" = lavoro di sistema).
func ViewerOf(ctx context.Context) string {
	v, _ := ctx.Value(viewerKey{}).(string)
	return v
}
