package release

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/devsecops/devboard"
	"regia/internal/modules/devsecops/internal/releasesql"
	"regia/internal/modules/devsecops/plan"
	"regia/internal/modules/devsecops/vulns"
	"regia/internal/platform/sqlval"
)

// ---------------------------------------------------------------------------
// Nel pannello «Rilasci e certificazioni»

// RelAsset è l'asset di un rilascio.
type RelAsset struct {
	ID         string     `json:"id"` // il rilascio dell'asset, per modificarlo
	Key        string     `json:"key"`
	Title      string     `json:"title"`
	Env        string     `json:"environment"`
	PlannedFor *time.Time `json:"planned_for"`
	Excluded   []RelOut   `json:"excluded"`
	createdAt  time.Time
	change     string
}

// RelOut è ciò che è stato lasciato fuori di proposito.
type RelOut struct {
	Name   string  `json:"name"`
	AppRef *string `json:"application_ref"`
}

// RelExpected è ciò che è previsto nel rilascio e che la pipeline non ha ancora mandato.
type RelExpected struct {
	PlanID  string  `json:"plan_id"`
	Name    string  `json:"name"`
	AppRef  *string `json:"application_ref"`
	App     *string `json:"application"`
	From    string  `json:"from"`
	Version string  `json:"version"`
	// Arrived: la versione c'è. Installed: nell'ambiente gira già, anche se nessuno ne ha dichiarato il rilascio.
	Arrived   bool `json:"arrived"`
	Installed bool `json:"installed"`
}

// relPlans è ciò che le persone hanno pianificato, per change.
type relPlans struct {
	open    []plan.PlanView // aperti; e quelli già arrivati di terze parti, che non sono tra i componenti
	assets  []*RelAsset
	running map[string]string // piano: la versione che gira nel suo ambiente
}

func (s *Service) loadRelPlans(ctx context.Context, tx pgx.Tx) (*relPlans, error) {
	out := &relPlans{}
	var err error
	if out.open, err = s.LoadVisiblePlans(ctx, tx, `(p.status = 'planned' or p.status = 'released' and p.asset_release_id is not null
		and exists (select 1 from ext_application x where x.tenant_id = p.tenant_id and x.element_id = p.application_id and x.origin = 'third_party'))
		order by p.status, p.planned_for nulls last, p.created_at limit 1000`); err != nil {
		return nil, err
	}
	ids := make([]string, len(out.open))
	for i, p := range out.open {
		ids[i] = p.ID
	}
	// Testuale: la vista delle versioni in esercizio (envRunningSQL) è un frammento SQL composto a runtime e condiviso con altri file.
	run, err := tx.Query(ctx, `select p.id::text, run.version from release_plans p
		join application_release_services sv on sv.tenant_id = p.tenant_id and (sv.id = p.service_id or p.service_id is null and sv.application_element_id = p.application_id)
		join (`+vulns.EnvRunningSQL("")+`) run on run.service_id = sv.id and lower(run.name) = p.environment
		where p.id = any($1::uuid[]) order by lower(run.version) = lower(p.version)`, ids)
	if err != nil {
		return nil, err
	}
	out.running = map[string]string{}
	var plan, version string
	if _, err := pgx.ForEachRow(run, []any{&plan, &version}, func() error { out.running[plan] = version; return nil }); err != nil {
		return nil, err
	}
	assets, err := releasesql.New(tx).RelAssets(ctx)
	if err != nil {
		return nil, err
	}
	out.assets = make([]*RelAsset, len(assets))
	for i, r := range assets {
		a := &RelAsset{ID: r.ArID, Key: sqlval.Deref(r.Ref), Title: r.Title, Env: r.Environment, createdAt: r.CreatedAt, change: r.ArChangeID}
		if r.PlannedFor.Valid {
			a.PlannedFor = &r.PlannedFor.Time
		}
		if err := json.Unmarshal(r.Excluded, &a.Excluded); err != nil {
			return nil, err
		}
		out.assets[i] = a
	}
	return out, nil
}

// changeOf è il change previsto per la versione di un servizio che non ne ha dichiarato uno.
func (p *relPlans) changeOf(b *devboard.BoardService, version string) string {
	for _, x := range p.open {
		if x.Status == "planned" && x.ChangeID != nil && strings.EqualFold(x.Version, version) && planCovers(x, b) {
			return *x.ChangeID
		}
	}
	return ""
}

// planCovers: il piano riguarda questo servizio.
func planCovers(p plan.PlanView, b *devboard.BoardService) bool {
	if p.ServiceID != nil {
		return *p.ServiceID == b.ID
	}
	return p.ApplicationID != nil && b.AppID != nil && *p.ApplicationID == *b.AppID
}

// expected sono i piani aperti del change per cui non è arrivato niente. Se è arrivata un'altra versione, il
// componente ricorda quale era prevista.
func (p *relPlans) expected(change string, ps []relPart) (out []RelExpected, planned map[string]string) {
	planned = map[string]string{}
	for _, x := range p.open {
		if sqlval.Deref(x.ChangeID) != change {
			continue
		}
		arrived := false
		for _, part := range ps {
			if planCovers(x, part.b) {
				arrived = true
				if !strings.EqualFold(part.v.Version, x.Version) {
					planned[part.b.ID] = x.Version
				}
			}
		}
		if arrived {
			continue
		}
		e := RelExpected{PlanID: x.ID, AppRef: x.ApplicationKey, App: x.Application, Version: x.Version, Arrived: x.Status == "released"}
		for _, n := range []*string{x.Space, x.Application, x.Service} {
			if n != nil {
				e.Name = *n
			}
		}
		if e.From = p.running[x.ID]; strings.EqualFold(e.From, x.Version) {
			e.From, e.Arrived, e.Installed = "", true, true
		}
		out = append(out, e)
	}
	return out, planned
}
