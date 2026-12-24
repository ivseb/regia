package vulns

import (
	"context"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/internal/vulnsql"
	"regia/internal/platform/sqlval"
)

// VulnGroup è un gruppo di vulnerabilità da correggere: quante sono e da quanti giorni, in media, sono aperte.
// ID e Name sono vuoti per quelle che non hanno un gruppo.
type VulnGroup struct {
	ID, Name      string
	Open, AgeDays int
}

// VulnGrouping dice quali vulnerabilità contare e come raggrupparle: per application, team, severity, type o month
// (il mese di scoperta). I mesi si contano nel fuso Zone; ciò che è stato scoperto prima di FirstMonth (AAAA-MM)
// si somma nel gruppo Earlier.
type VulnGrouping struct {
	By          string
	Application string
	// Followed limita a quelle che la persona segue, come VulnFilter.Followed.
	Followed   bool
	Zone       *time.Location
	FirstMonth string
	Earlier    string
}

var vulnGroupings = []string{"application", "team", "severity", "month", "type"}

// GroupVulns raggruppa le vulnerabilità da correggere che la persona vede e ne dà il totale, contando ogni
// vulnerabilità una volta sola.
func (s *Service) GroupVulns(ctx context.Context, tx pgx.Tx, actor engine.Actor, g VulnGrouping) ([]VulnGroup, VulnGroup, error) {
	total := VulnGroup{}
	if !actor.Has(core.PermRead) {
		return nil, total, engine.ErrForbidden
	}
	if !slices.Contains(vulnGroupings, g.By) {
		return nil, total, engine.InvalidValue("by", "raggruppamento non valido")
	}
	zone := "UTC"
	if g.Zone != nil {
		zone = g.Zone.String()
	}
	rows, err := vulnsql.New(tx).GroupOpenVulns(ctx, vulnsql.GroupOpenVulnsParams{
		Now: pgtype.Timestamptz{Time: s.NowUTC(), Valid: true}, GroupBy: g.By, Zone: zone, FirstMonth: g.FirstMonth, Earlier: g.Earlier,
		Application: sqlval.OptionalString(g.Application), Followed: g.Followed, MemberID: sqlval.OptionalString(actor.MemberID)})
	if err != nil {
		return nil, total, err
	}
	out := []VulnGroup{}
	for _, r := range rows {
		v := VulnGroup{ID: r.ID, Name: r.Name, Open: int(r.Open), AgeDays: int(r.AgeDays)}
		if r.IsTotal {
			total = v
			continue
		}
		out = append(out, v)
	}
	return out, total, nil
}
