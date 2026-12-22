package importer

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/importer/internal/importsql"
	"regia/internal/platform/db"
)

// resolveSprints: gli sprint usati dalle issue (e quelli letti dall'API), nuovi o già
// importati nello spazio.
func (p *plan) resolveSprints(ctx context.Context, tx pgx.Tx) error {
	if !p.m.Include.Sprints {
		return nil
	}
	p.collectSprints()
	p.renumberSprints()
	if len(p.sprints) == 0 {
		return nil
	}
	q := importsql.New(tx)
	if err := p.markExistingSprints(ctx, q); err != nil {
		return err
	}
	return p.limitActiveSprints(ctx, q)
}

// collectSprints crea gli sprint citati dagli elementi e assegna a ciascuno il più recente.
func (p *plan) collectSprints() {
	info := map[string]SprintInfo{}
	for _, s := range p.ds.Sprints {
		info[s.Name] = s
	}
	idx := map[string]int{}
	// Tutti gli sprint citati si creano (con le loro date: sono la storia del team); ogni
	// elemento è pianificato nell'ultimo dell'elenco, il più recente.
	for _, pi := range p.issues {
		for i := len(pi.src.Sprints) - 1; i >= 0; i-- {
			name := pi.src.Sprints[i]
			t := p.m.Sprints[name]
			if t.Skip {
				continue
			}
			j, ok := idx[name]
			if !ok {
				ps := p.newSprint(name, t, info[name])
				j = len(p.sprints)
				idx[name] = j
				p.sprints = append(p.sprints, ps)
			}
			if pi.sprint < 0 {
				pi.sprint = j
			}
		}
	}
}

// newSprint prepara uno sprint nuovo con stato, date e obiettivo (la mappatura vince sull'origine).
func (p *plan) newSprint(name string, t SprintTarget, in SprintInfo) *pSprint {
	ps := &pSprint{name: name, key: "sprint:" + p.space.key + ":" + name, id: db.NewID(), state: t.State}
	if ps.state == "" {
		ps.state = map[string]string{"future": "planned", "active": "active", "closed": "closed"}[strings.ToLower(in.State)]
	}
	if ps.state == "" {
		ps.state = "planned"
	}
	start, end := t.Start, t.End
	if start == "" {
		start = in.Start
	}
	if end == "" {
		end = in.End
	}
	for k, v := range map[**time.Time]string{&ps.start: start, &ps.end: end} {
		if v == "" {
			continue
		}
		if d, err := parseDate(v, p.dateFmt, p.loc); err == nil {
			x := dayOnly(d, p.loc)
			*k = &x
		}
	}
	ps.goal = in.Goal
	return ps
}

// renumberSprints ordina gli sprint e riallinea l'indice di quello di ogni elemento.
func (p *plan) renumberSprints() {
	// Numeri degli sprint in ordine di inizio (poi di nome: «Sprint 2» prima di «Sprint 10»).
	order := make([]int, len(p.sprints))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(a, b int) bool {
		sa, sb := p.sprints[order[a]], p.sprints[order[b]]
		if sa.start != nil && sb.start != nil && !sa.start.Equal(*sb.start) {
			return sa.start.Before(*sb.start)
		}
		return naturalLess(sa.name, sb.name)
	})
	pos := make([]int, len(order))
	sorted := make([]*pSprint, len(order))
	for n, old := range order {
		pos[old], sorted[n] = n, p.sprints[old]
	}
	p.sprints = sorted
	for _, pi := range p.issues {
		if pi.sprint >= 0 {
			pi.sprint = pos[pi.sprint]
		}
	}
}

// markExistingSprints riconosce gli sprint già importati in precedenza.
func (p *plan) markExistingSprints(ctx context.Context, q *importsql.Queries) error {
	keys := make([]string, len(p.sprints))
	for i, s := range p.sprints {
		keys[i] = s.key
	}
	found, err := q.ListLiveElementIDsByOrigin(ctx, importsql.ListLiveElementIDsByOriginParams{System: p.system, Keys: keys})
	if err != nil {
		return err
	}
	for _, f := range found {
		for _, s := range p.sprints {
			if s.key == f.SourceKey {
				s.id, s.existing = f.ID, true
			}
		}
	}
	return nil
}

// limitActiveSprints lascia un solo sprint attivo per spazio.
func (p *plan) limitActiveSprints(ctx context.Context, q *importsql.Queries) error {
	// Un solo sprint attivo per spazio (il gate dei processi lo chiede): gli altri restano pianificati.
	active := 0
	if !p.space.isNew {
		n, err := q.CountOtherActiveSprints(ctx, importsql.CountOtherActiveSprintsParams{SpaceID: p.space.id, SprintIds: sprintIDs(p.sprints)})
		if err != nil {
			return err
		}
		active = int(n)
	}
	for i := len(p.sprints) - 1; i >= 0; i-- {
		s := p.sprints[i]
		if s.state != "active" {
			continue
		}
		if active > 0 {
			s.state = "planned"
			p.warnings = append(p.warnings, fmt.Sprintf("lo sprint «%s» resta pianificato: nello spazio c'è già uno sprint attivo", s.name))
			continue
		}
		active++
	}
	return nil
}

func sprintIDs(list []*pSprint) []string {
	out := make([]string, 0, len(list))
	for _, s := range list {
		if s.existing {
			out = append(out, s.id)
		}
	}
	return out
}
