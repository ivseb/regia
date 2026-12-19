package reorg

import (
	"context"
	"sort"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
)

// PersonChange dice, per una persona, le unità del cui lavoro guadagna o perde la lettura o la scrittura.
type PersonChange struct {
	MemberID   string   `json:"member_id"`
	Name       string   `json:"name"`
	GainsRead  []string `json:"gains_read"`
	LosesRead  []string `json:"loses_read"`
	GainsWrite []string `json:"gains_write"`
	LosesWrite []string `json:"loses_write"`
}

// PreviewResult è l'effetto della riorganizzazione prima di applicarla.
type PreviewResult struct {
	People []PersonChange `json:"people"`
	// Elements: oggetti delle unità toccate, che cambiano perimetro con loro (la loro unità resta la stessa).
	Elements int `json:"elements"`
	// OpenSteps: passi di firma aperti su quegli oggetti; restano a chi doveva firmare.
	OpenSteps int `json:"open_steps"`
}

type grant struct{ member, perm, unit string }

// Preview applica gli spostamenti dentro un punto di ripristino, confronta il perimetro delle persone prima
// e dopo e annulla tutto. Un errore (un ciclo, un'unità da chiudere con unità sotto) esce come errore di
// validazione, come lo darebbe l'applicazione vera.
func Preview(ctx context.Context, tx pgx.Tx, a engine.Actor, id string) (*PreviewResult, error) {
	r, err := Get(ctx, tx, a, id)
	if err != nil {
		return nil, err
	}
	units := []string{}
	for _, m := range r.Moves {
		units = append(units, m.UnitID)
	}
	var touched []string
	if err := tx.QueryRow(ctx, `select coalesce(array_agg(distinct s)::text[], '{}') from unnest($1::uuid[]) u, org_subtree(u) s`, units).Scan(&touched); err != nil {
		return nil, err
	}
	before, err := perimeter(ctx, tx, touched)
	if err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, "savepoint reorg_preview"); err != nil {
		return nil, err
	}
	after, err := func() (map[grant]bool, error) {
		if err := applyMoves(ctx, tx, r.Moves); err != nil {
			return nil, err
		}
		return perimeter(ctx, tx, touched)
	}()
	if _, rbErr := tx.Exec(ctx, "rollback to savepoint reorg_preview"); rbErr != nil {
		return nil, rbErr
	}
	if err != nil {
		return nil, err
	}
	out := &PreviewResult{People: []PersonChange{}}
	if out.People, err = diff(ctx, tx, before, after); err != nil {
		return nil, err
	}
	err = tx.QueryRow(ctx, `select count(*), (select count(*) from approval_steps st
		  join approval_requests rq on rq.tenant_id = st.tenant_id and rq.id = st.request_id
		  join elements e on e.tenant_id = rq.tenant_id and e.id = rq.element_id
		  where st.decision = 'pending' and rq.status = 'pending' and e.unit_id = any($1::uuid[]))
		from elements where unit_id = any($1::uuid[]) and deleted_at is null`, touched).Scan(&out.Elements, &out.OpenSteps)
	return out, err
}

// perimeter: per le persone attive, le unità toccate che stanno nel loro perimetro di lettura e scrittura.
func perimeter(ctx context.Context, tx pgx.Tx, touched []string) (map[grant]bool, error) {
	rows, err := tx.Query(ctx, `select m.id::text, p.perm, u::text from members m
		cross join (values ('element.read'), ('element.write')) p(perm)
		cross join lateral unnest(perimeter_units(m.id, p.perm)) u
		where m.status = 'active' and u = any($1::uuid[])`, touched)
	if err != nil {
		return nil, err
	}
	out := map[grant]bool{}
	var g grant
	_, err = pgx.ForEachRow(rows, []any{&g.member, &g.perm, &g.unit}, func() error {
		out[g] = true
		return nil
	})
	return out, err
}

func diff(ctx context.Context, tx pgx.Tx, before, after map[grant]bool) ([]PersonChange, error) {
	people := map[string]*PersonChange{}
	note := func(g grant, gained bool) {
		p := people[g.member]
		if p == nil {
			p = &PersonChange{MemberID: g.member, GainsRead: []string{}, LosesRead: []string{}, GainsWrite: []string{}, LosesWrite: []string{}}
			people[g.member] = p
		}
		switch {
		case g.perm == "element.read" && gained:
			p.GainsRead = append(p.GainsRead, g.unit)
		case g.perm == "element.read":
			p.LosesRead = append(p.LosesRead, g.unit)
		case gained:
			p.GainsWrite = append(p.GainsWrite, g.unit)
		default:
			p.LosesWrite = append(p.LosesWrite, g.unit)
		}
	}
	for g := range after {
		if !before[g] {
			note(g, true)
		}
	}
	for g := range before {
		if !after[g] {
			note(g, false)
		}
	}
	names, err := nameMap(ctx, tx, people)
	if err != nil {
		return nil, err
	}
	out := make([]PersonChange, 0, len(people))
	for _, p := range people {
		p.Name = names[p.MemberID]
		for _, list := range []*[]string{&p.GainsRead, &p.LosesRead, &p.GainsWrite, &p.LosesWrite} {
			for i, u := range *list {
				(*list)[i] = names[u]
			}
			sort.Strings(*list)
		}
		out = append(out, *p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// nameMap dà i nomi delle persone e delle unità che compaiono nel confronto.
func nameMap(ctx context.Context, tx pgx.Tx, people map[string]*PersonChange) (map[string]string, error) {
	ids := []string{}
	for id, p := range people {
		ids = append(ids, id)
		for _, list := range [][]string{p.GainsRead, p.LosesRead, p.GainsWrite, p.LosesWrite} {
			ids = append(ids, list...)
		}
	}
	rows, err := tx.Query(ctx, `select id::text, display_name from members where id = any($1::uuid[])
		union all select id::text, name from org_units where id = any($1::uuid[])`, ids)
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	var id, name string
	_, err = pgx.ForEachRow(rows, []any{&id, &name}, func() error {
		out[id] = name
		return nil
	})
	return out, err
}
