package posture

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/internal/posturesql"
	"regia/internal/modules/devsecops/vulns"
	"regia/internal/platform/rbac"
	"regia/internal/platform/sqlval"
)

// canReadAll: chi legge le vulnerabilità di tutta l'organizzazione.
func canReadAll(a engine.Actor) bool { return a.Has(rbac.VulnRead) || a.Has(rbac.TenantAdmin) }

// scope è l'insieme delle applicazioni che la sintesi guarda.
type scope struct {
	apps []Application
	byID map[string]*Application
	ids  []string
}

func newScope(apps []Application) *scope {
	s := &scope{apps: apps, byID: make(map[string]*Application, len(apps)), ids: make([]string, 0, len(apps))}
	for i := range apps {
		s.byID[apps[i].ID] = &apps[i]
		s.ids = append(s.ids, apps[i].ID)
	}
	return s
}

// load legge le applicazioni visibili a chi guarda. Senza il permesso sulle vulnerabilità restano solo quelle di cui
// la persona è referente, ed è un diniego se non lo è di nessuna.
func (s *Service) load(ctx context.Context, tx pgx.Tx, actor engine.Actor, f Filter) ([]Application, error) {
	q := posturesql.New(tx)
	all := canReadAll(actor)
	// Chi guida un team vede le sue anche senza altri permessi: è a lui che la sicurezza fa le domande.
	if all && !actor.Has(core.PermRead) {
		return nil, engine.ErrForbidden
	}
	if !all {
		leads, err := q.LeadsTeams(ctx, sqlval.OptionalString(actor.MemberID))
		if err != nil {
			return nil, err
		}
		if !leads || !f.Mine {
			return nil, engine.ErrForbidden
		}
	}
	return s.fetch(ctx, tx, posturesql.ApplicationsParams{Application: f.Application, OnlyMine: f.Mine, LedOnly: !all, MemberID: sqlval.OptionalString(actor.MemberID)}, actor)
}

// fetch legge le applicazioni senza controllare i permessi di chi guarda: lo fa chi la chiama. Le riservate che non può
// vedere restano comunque fuori.
func (s *Service) fetch(ctx context.Context, tx pgx.Tx, p posturesql.ApplicationsParams, actor engine.Actor) ([]Application, error) {
	q := posturesql.New(tx)
	units, err := loadUnits(ctx, q)
	if err != nil {
		return nil, err
	}
	rows, err := q.Applications(ctx, p)
	if err != nil {
		return nil, err
	}
	out := make([]Application, 0, len(rows))
	for _, r := range rows {
		a := Application{ID: r.ID, Key: sqlval.Deref(r.Ref), Title: r.Title, Team: r.Team, Lead: r.Lead, Supplier: r.Supplier, Exposed: r.Exposed,
			Important: r.Criticality == "critical" || r.Criticality == "high" || r.SupportsCriticalFunction,
			Yours:     r.LeadID != "" && r.LeadID == actor.MemberID, leadID: r.LeadID, thirdParty: r.Origin == "third_party",
			inUse: r.Lifecycle != "plan" && r.Lifecycle != "build", rated: r.Criticality != "", valuable: r.Valuable, criticality: r.Criticality,
			planned: r.Lifecycle == "plan" || r.Lifecycle == "build", operating: r.Lifecycle == "run" || r.Lifecycle == "phase_out"}
		a.AreaID, a.Area, a.ancestors = units.area(r.TeamID)
		out = append(out, a)
	}
	return out, nil
}

type unit struct{ id, name, parent, kind string }

type unitTree map[string]unit

func loadUnits(ctx context.Context, q *posturesql.Queries) (unitTree, error) {
	rows, err := q.Units(ctx)
	if err != nil {
		return nil, err
	}
	t := unitTree{}
	for _, r := range rows {
		t[r.ID] = unit{id: r.ID, name: r.Name, parent: r.ParentID, kind: r.Kind}
	}
	return t, nil
}

// area è la prima unità sopra il team che non sia a sua volta un team: ciò che in azienda si chiama «area».
// Un team senza niente sopra fa da area a sé.
func (t unitTree) area(team string) (id, name string, ancestors []string) {
	for u, ok := t[team]; ok && len(ancestors) < 20; u, ok = t[u.parent] {
		ancestors = append(ancestors, u.id)
		if id == "" && u.kind != "team" && u.kind != "supplier" && u.kind != "program" {
			id, name = u.id, u.name
		}
	}
	if u, ok := t[team]; ok && id == "" {
		id, name = u.id, u.name
	}
	return id, name, ancestors
}

// keep applica i filtri che si leggono sull'applicazione.
func (f Filter) keep(a Application) bool {
	switch {
	case !f.Everything && !f.Mine && !a.Important:
		return false
	case f.Area != "" && !slices.Contains(a.ancestors, f.Area):
		return false
	case f.Supplier == InHouse:
		return a.Supplier == "" && !a.thirdParty
	case f.Supplier != "":
		return a.Supplier == f.Supplier
	}
	return true
}

// options raccoglie le aree e i fornitori fra cui si può scegliere, dalle applicazioni prima dei filtri.
func options(apps []Application) (areas []Option, suppliers []string) {
	areas, suppliers = []Option{}, []string{}
	seen := map[string]bool{}
	for _, a := range apps {
		if a.AreaID != "" && !seen[a.AreaID] {
			seen[a.AreaID] = true
			areas = append(areas, Option{ID: a.AreaID, Name: a.Area})
		}
		if a.Supplier != "" && !slices.Contains(suppliers, a.Supplier) {
			suppliers = append(suppliers, a.Supplier)
		}
	}
	slices.SortFunc(areas, func(x, y Option) int { return strings.Compare(strings.ToLower(x.Name), strings.ToLower(y.Name)) })
	slices.SortFunc(suppliers, func(x, y string) int { return strings.Compare(strings.ToLower(x), strings.ToLower(y)) })
	return areas, suppliers
}

func moment(t pgtype.Timestamptz) *time.Time {
	if !t.Valid {
		return nil
	}
	return &t.Time
}

func stamp(t time.Time) pgtype.Timestamptz { return pgtype.Timestamptz{Time: t, Valid: true} }

// secures: chi lavora da sicurezza chiede, sollecita e chiude; chi configura DevSecOps anche.
func secures(a engine.Actor) bool { return vulns.CanSecure(a) || core.CanConfigure(a) }
