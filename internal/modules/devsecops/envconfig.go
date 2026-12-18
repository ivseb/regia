package devsecops

import (
	"context"
	"encoding/json"
	"errors"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

// Ambienti e rami governati (Prepara → «Ambienti e rami»): tipo, alias e «da ignorare» per ogni
// ambiente visto, i rami duraturi che si mostrano nella matrice, l'ambiente detto da un'analisi.

// EnvKinds sono i tipi di ambiente, dal primo all'ultimo del percorso. Vuoto: non detto.
var EnvKinds = []string{"development", "integration", "testing", "preproduction", "production"}

var kindByName = map[string]string{
	"dev": "development", "development": "development", "sviluppo": "development", "alpha": "development",
	"int": "integration", "integration": "integration", "integrazione": "integration",
	"test": "testing", "qa": "testing", "collaudo": "testing", "uat": "testing", "staging": "testing", "stage": "testing",
	"pre": "preproduction", "preprod": "preproduction", "pre-prod": "preproduction", "preproduzione": "preproduction", "beta": "preproduction",
}

// envKind è il tipo che Regia propone per un ambiente nuovo, dal nome.
func envKind(name string, prod bool) string {
	if prod {
		return "production"
	}
	return kindByName[strings.ToLower(name)]
}

// EnvConfig è un ambiente nella configurazione.
type EnvConfig struct {
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	Production bool     `json:"production"`
	Ordinal    int      `json:"ordinal"`
	Kind       string   `json:"kind"`
	Ignored    bool     `json:"ignored"`
	Aliases    []string `json:"aliases"`
	// Services e LastDeploy: quanti servizi ci hanno girato e quando l'ultimo deploy.
	Services   int        `json:"services"`
	LastDeploy *time.Time `json:"last_deploy"`
}

const envConfigSQL = `select e.id::text, e.name, e.is_production, e.ordinal, e.kind, e.ignored, e.aliases,
		(select count(distinct d.service_id)::int from deployments_live d where d.tenant_id = e.tenant_id and d.environment_id = e.id),
		(select max(d.started_at) from deployments d where d.tenant_id = e.tenant_id and d.environment_id = e.id)
	from environments e order by e.ignored, e.ordinal, e.name`

func envConfigs(ctx context.Context, tx pgx.Tx) ([]EnvConfig, error) {
	rows, err := tx.Query(ctx, envConfigSQL)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[EnvConfig])
}

// DefaultDurableBranches: i rami che durano, nei flussi più comuni. Il tenant li cambia.
var DefaultDurableBranches = []string{"main", "master", "develop", "release/*", "hotfix/*"}

// durableBranches sono i modelli dei rami duraturi (glob: release/* vale per release/2.6).
func durableBranches(ctx context.Context, tx pgx.Tx) ([]string, error) {
	var bs []string
	err := tx.QueryRow(ctx, "select durable_branches from devsecops_settings").Scan(&bs)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && bs == nil) {
		return slices.Clone(DefaultDurableBranches), nil
	}
	return bs, err
}

func branchIsDurable(patterns []string, branch string) bool {
	b := strings.TrimPrefix(strings.TrimSpace(branch), "refs/heads/")
	for _, p := range patterns {
		if ok, _ := path.Match(p, b); ok || strings.EqualFold(p, b) {
			return true
		}
	}
	return false
}

// BranchSettings sono i rami duraturi (Default: valgono quelli predefiniti) e dopo quanti giorni un ramo
// fermo esce dalla vista. Days a zero in salvataggio lascia il valore che c'è.
type BranchSettings struct {
	Durable []string `json:"durable_branches"`
	Default bool     `json:"default"`
	Days    int      `json:"branch_days"`
}

// Branches restituisce i rami duraturi.
func (s *Service) Branches(ctx context.Context, tx pgx.Tx, actor engine.Actor) (*BranchSettings, error) {
	if !actor.Has(PermRead) && !CanConfigure(actor) {
		return nil, engine.ErrForbidden
	}
	var bs []string
	days := defaultBranchDays
	err := tx.QueryRow(ctx, "select durable_branches, branch_days from devsecops_settings").Scan(&bs, &days)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	if bs == nil {
		return &BranchSettings{Durable: slices.Clone(DefaultDurableBranches), Default: true, Days: days}, nil
	}
	return &BranchSettings{Durable: bs, Days: days}, nil
}

// SaveBranches salva i rami duraturi. Un elenco vuoto vuol dire nessun ramo nella matrice.
func (s *Service) SaveBranches(ctx context.Context, tx pgx.Tx, actor engine.Actor, in BranchSettings) (*BranchSettings, error) {
	if !CanConfigure(actor) {
		return nil, engine.ErrForbidden
	}
	out := []string{}
	for _, p := range in.Durable {
		p = strings.TrimPrefix(strings.TrimSpace(p), "refs/heads/")
		if p == "" || slices.Contains(out, p) {
			continue
		}
		if _, err := path.Match(p, "x"); err != nil || len(p) > 120 {
			return nil, engine.InvalidValue("durable_branches", "modello di ramo non valido: %s", p)
		}
		out = append(out, p)
	}
	if len(out) > 50 {
		return nil, engine.OutOfRange("durable_branches", 0, 50, "al massimo 50 modelli di ramo")
	}
	if in.Days != 0 && (in.Days < 1 || in.Days > 365) {
		return nil, engine.OutOfRange("branch_days", 1, 365, "i giorni vanno da 1 a 365")
	}
	// Senza impostazioni salvate i tempi di supporto dei runtime sono quelli predefiniti:
	// la riga nuova li copia, così non spariscono.
	raw, err := json.Marshal(defaultRuntimes)
	if err != nil {
		return nil, err
	}
	var days int
	if err := tx.QueryRow(ctx, `insert into devsecops_settings (tenant_id, runtimes, durable_branches, branch_days, updated_by, updated_at)
		values (app_tenant(), $1, $2, coalesce(nullif($4, 0), $5), $3, now())
		on conflict (tenant_id) do update set durable_branches = excluded.durable_branches, branch_days = coalesce(nullif($4, 0), devsecops_settings.branch_days),
			updated_by = excluded.updated_by, updated_at = now() returning branch_days`,
		raw, out, sqlval.NullableTrim(actor.MemberID), in.Days, defaultBranchDays).Scan(&days); err != nil {
		return nil, err
	}
	if err := auditEvent(ctx, tx, actor, "devsecops.branches.update", "devsecops_settings", "", map[string]any{"durable_branches": out, "branch_days": days}); err != nil {
		return nil, err
	}
	return &BranchSettings{Durable: out, Days: days}, nil
}

// declareFromReport: un'analisi che dice l'ambiente (l'analisi periodica di prod) fa da
// dichiarazione solo se Regia non ha mai visto deploy del servizio in quell'ambiente. Se li ha
// visti valgono quelli: un'analisi non sposta la versione che gira.
func (s *Service) declareFromReport(ctx context.Context, tx pgx.Tx, ref svcRef, env, version, digest string, at time.Time) error {
	st, err := loadSettings(ctx, tx)
	if err != nil {
		return err
	}
	envID, _, err := ensureEnv(ctx, tx, env, st)
	if err != nil {
		return err
	}
	var ignored, seen bool
	if err := tx.QueryRow(ctx, `select e.ignored, exists (select 1 from deployments d where d.service_id = $2 and d.environment_id = e.id)
		from environments e where e.id = $1`, envID, ref.ID).Scan(&ignored, &seen); err != nil {
		return err
	}
	if ignored || seen {
		return nil
	}
	if _, err := tx.Exec(ctx, `insert into deployments (tenant_id, id, application_element_id, environment_id, version, status, started_at, finished_at,
			external_ref, service_id, digest, source)
		values (app_tenant(), $1, $2, $3, $4, 'succeeded', $5, $5, $6, $7, $8, 'pipeline')
		on conflict do nothing`,
		db.NewID(), sqlval.NullableTrim(ref.AppID), envID, version, at, "scan:"+env+":"+version, ref.ID, sqlval.NullableTrim(digest)); err != nil {
		return err
	}
	if err := markInstalled(ctx, tx, ref.ID, envID, at); err != nil {
		return err
	}
	return s.refreshFindings(ctx, tx, ref.ID)
}
