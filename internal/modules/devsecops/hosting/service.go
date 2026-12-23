package hosting

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/devboard"
	"regia/internal/modules/devsecops/internal/hostingsql"
	"regia/internal/modules/devsecops/plan"
	"regia/internal/modules/devsecops/vulns"
	"regia/internal/platform/rbac"
	"regia/internal/platform/sqlval"
)

// Ogni servizio sottostante entra con un nome suo.
type (
	coreService     = core.Service
	vulnsService    = vulns.Service
	devboardService = devboard.Service
)

// Service gestisce piattaforme e protezioni.
type Service struct {
	*coreService
	*vulnsService
	*devboardService
}

// New compone il servizio con quelli dei pacchetti su cui si appoggia.
func New(coreSvc *core.Service, vulnsSvc *vulns.Service, devboardSvc *devboard.Service) *Service {
	return &Service{coreService: coreSvc, vulnsService: vulnsSvc, devboardService: devboardSvc}
}

// secures: chi lavora da sicurezza, o configura DevSecOps.
func secures(a engine.Actor) bool { return vulns.CanSecure(a) || core.CanConfigure(a) }

// describes: chi può dire dove gira un'applicazione. Lo sa chi governa i rilasci, e lo chiede la sicurezza.
func describes(a engine.Actor) bool { return plan.CanManageReleases(a) || secures(a) }

// readsProtections: l'elenco delle difese non è per tutti.
func readsProtections(a engine.Actor) bool { return a.Has(rbac.VulnRead) || secures(a) }

func duplicate(err error, format string) error {
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "23505" {
		return engine.Duplicate("name", format)
	}
	return err
}

func cleanName(name string) (string, error) {
	n := core.Clip(name, 120)
	if n == "" {
		return "", engine.Required("name", "serve un nome")
	}
	return n, nil
}

func oneOf(field, v string, allowed []string) error {
	if !slices.Contains(allowed, v) {
		return engine.InvalidValue(field, "valore non ammesso: %s (%s)", v, strings.Join(allowed, ", "))
	}
	return nil
}

func team(ctx context.Context, tx pgx.Tx, id string) (*string, error) {
	if id == "" {
		return nil, nil
	}
	known, err := hostingsql.New(tx).TeamKnown(ctx, id)
	if err != nil {
		return nil, err
	}
	if !known {
		return nil, engine.NotFound("team_id", "team", "team inesistente")
	}
	return sqlval.OptionalString(id), nil
}

func day(field, v string) (*time.Time, error) {
	if v == "" {
		return nil, nil
	}
	d, err := time.Parse(time.DateOnly, v)
	if err != nil {
		return nil, engine.InvalidValue(field, "la data va scritta AAAA-MM-GG")
	}
	return &d, nil
}

func dayText(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.Format(time.DateOnly)
}
