package pipeline

import (
	"context"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/internal/pipelinesql"
	"regia/internal/platform/i18n"
)

// ---------------------------------------------------------------------------
// Anteprima dell'impatto di una politica

// Transition conta i passaggi da uno stato a un altro.
type Transition struct {
	From     string `json:"from"`
	To       string `json:"to"`
	Apps     int    `json:"apps"`
	Services int    `json:"services"`
}

// ImpactItem è un'applicazione o un servizio che cambia stato.
type ImpactItem struct {
	Kind string `json:"kind"` // application | service
	ID   string `json:"id"`
	Key  string `json:"key,omitempty"`
	Name string `json:"name"`
	From string `json:"from"`
	To   string `json:"to"`
	Of   string `json:"of,omitempty"` // per un servizio, l'applicazione
}

// ImpactReview è un'applicazione i cui piani di rilascio vanno rivisti perché la nuova politica
// ne cambia lo stato: con il team responsabile e il numero di piani coinvolti.
type ImpactReview struct {
	Key   string `json:"key"`
	Name  string `json:"name"`
	Team  string `json:"team"`
	Plans int    `json:"plans"`
}

// Impact è quanto cambia salvando una politica.
type Impact struct {
	Review           []ImpactReview  `json:"review"`
	Teams            int             `json:"teams"`
	Plans            int             `json:"plans"`
	Unowned          int             `json:"unowned"`
	BeforeConfigured bool            `json:"before_configured"`
	Before           ImpactSide      `json:"before"`
	After            ImpactSide      `json:"after"`
	ChangedApps      int             `json:"changed_apps"`
	ChangedServices  int             `json:"changed_services"`
	Transitions      []Transition    `json:"transitions"`
	Items            []ImpactItem    `json:"items"`
	Changes          []Change        `json:"changes"`
	Problems         []PolicyProblem `json:"problems"`
}

// ImpactSide è la distribuzione degli stati prima o dopo.
type ImpactSide struct {
	Apps     Counts `json:"apps"`
	Services Counts `json:"services"`
}

// PolicyImpact confronta la politica salvata con una bozza: quante applicazioni e servizi
// cambiano stato, senza salvare niente.
func (s *Service) PolicyImpact(ctx context.Context, tx pgx.Tx, actor engine.Actor, draft PolicyDef) (*Impact, error) {
	if !actor.Has(core.PermRead) && !core.CanConfigure(actor) {
		return nil, engine.ErrForbidden
	}
	im := &Impact{Review: []ImpactReview{}, Transitions: []Transition{}, Items: []ImpactItem{}, Changes: []Change{}, Problems: []PolicyProblem{}}
	if ps := draft.Normalize(); len(ps) > 0 {
		im.Problems = ps
		return im, nil
	}
	cur, _, err := LoadPolicy(ctx, tx)
	if err != nil {
		return nil, err
	}
	im.BeforeConfigured = cur != nil
	im.Changes = ChangesIn(i18n.Lang(ctx), DiffPolicy(cur, &draft))
	apps, _, err := loadFleet(ctx, tx, draft.ExposureField, nil)
	if err != nil {
		return nil, err
	}
	apps0, err := loadFleetBefore(ctx, tx, cur, &draft, apps)
	if err != nil {
		return nil, err
	}
	before := map[string]AppAdherence{}
	for _, a := range apps0 {
		before[a.ID] = evalApp(cur, a)
	}
	b := &impactBuilder{im: im, trans: map[[2]string]*Transition{}}
	var review []string
	for _, a := range apps {
		af := evalApp(&draft, a)
		if af.Status != StAdherent {
			review = append(review, a.ID)
		}
		b.visitApp(a, af, before)
	}
	if len(review) > 0 {
		if err := loadImpactReview(ctx, tx, im, review); err != nil {
			return nil, err
		}
	}
	for _, t := range b.trans {
		im.Transitions = append(im.Transitions, *t)
	}
	slices.SortFunc(im.Transitions, func(a, b Transition) int {
		return strings.Compare(a.From+">"+a.To, b.From+">"+b.To)
	})
	return im, nil
}

// loadFleetBefore legge le applicazioni con cui valutare la politica salvata.
// La classe dipende dal campo dell'esposizione: se cambia, la politica salvata si valuta
// con i propri dati. Il caso comune (stesso campo) usa la stessa lettura.
func loadFleetBefore(ctx context.Context, tx pgx.Tx, cur, draft *PolicyDef, apps []*fleetApp) ([]*fleetApp, error) {
	var apps0 []*fleetApp
	var err error
	if cur != nil {
		if cur.ExposureField == draft.ExposureField {
			apps0 = apps
		} else if apps0, _, err = loadFleet(ctx, tx, cur.ExposureField, nil); err != nil {
			return nil, err
		}
	}
	return apps0, nil
}

// impactBuilder accumula conteggi, elementi e transizioni dell'impatto di una bozza.
type impactBuilder struct {
	im    *Impact
	trans map[[2]string]*Transition
}

func (b *impactBuilder) bump(from, to string, app bool) {
	t := b.trans[[2]string{from, to}]
	if t == nil {
		t = &Transition{From: from, To: to}
		b.trans[[2]string{from, to}] = t
	}
	if app {
		t.Apps++
	} else {
		t.Services++
	}
}

func (b *impactBuilder) visitApp(a *fleetApp, af AppAdherence, before map[string]AppAdherence) {
	im := b.im
	im.After.Apps.add(af.Status)
	bf, had := before[a.ID]
	if had {
		im.Before.Apps.add(bf.Status)
	}
	from := ""
	if had {
		from = bf.Status
	}
	if had && bf.Status != af.Status {
		im.ChangedApps++
		b.bump(from, af.Status, true)
		im.Items = append(im.Items, ImpactItem{Kind: "application", ID: a.ID, Key: a.Key, Name: a.Name, From: from, To: af.Status})
	}
	bsv := map[string]ServiceAdherence{}
	for _, sv := range bf.Services {
		bsv[sv.ID] = sv
	}
	for _, sv := range af.Services {
		im.After.Services.add(sv.Status)
		bs, ok := bsv[sv.ID]
		if ok {
			im.Before.Services.add(bs.Status)
		}
		if ok && bs.Status != sv.Status {
			im.ChangedServices++
			b.bump(bs.Status, sv.Status, false)
			im.Items = append(im.Items, ImpactItem{Kind: "service", ID: sv.ID, Name: sv.Name, From: bs.Status, To: sv.Status, Of: a.Key})
		}
	}
}

func loadImpactReview(ctx context.Context, tx pgx.Tx, im *Impact, review []string) error {
	rows, err := pipelinesql.New(tx).ImpactReviewApplications(ctx, review)
	if err != nil {
		return err
	}
	teams := map[string]bool{}
	for _, r := range rows {
		entry := ImpactReview{Key: r.Ref, Name: r.Title, Team: r.Team, Plans: int(r.Plans)}
		im.Review = append(im.Review, entry)
		im.Plans += entry.Plans
		if r.TeamID == "" {
			im.Unowned++
		} else {
			teams[r.TeamID] = true
		}
	}
	im.Teams = len(teams)
	return nil
}
