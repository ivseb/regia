package reorg

import (
	"context"
	"errors"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/platform/rbac"
)

// Reason è un motivo per cui una persona poteva vedere l'oggetto.
type Reason struct {
	// Kind: org_role, assignment, manager, membership, element, share, reporter, assignee.
	Kind string `json:"kind"`
	Unit string `json:"unit,omitempty"`
	Role string `json:"role,omitempty"`
}

// Viewer è una persona con i suoi motivi.
type Viewer struct {
	MemberID string   `json:"member_id"`
	Name     string   `json:"name"`
	Reasons  []Reason `json:"reasons"`
}

// History risponde a «chi poteva vedere questo oggetto in quella data».
type History struct {
	At   string `json:"at"`
	Unit string `json:"unit"`
	// OpenToInternal: l'unità responsabile (o una sopra) era aperta: la vedevano tutti gli interni.
	OpenToInternal bool `json:"open_to_internal"`
	// Confidential: l'oggetto è riservato; l'elenco è filtrato con il pubblico di oggi.
	Confidential bool     `json:"confidential"`
	Viewers      []Viewer `json:"viewers"`
}

// WhoCouldSee ricostruisce chi poteva vedere l'oggetto alla fine del giorno indicato, dalla storia di
// incarichi, appartenenze, albero e unità responsabile. Lo chiede chi amministra o chi rivede gli accessi.
// Restano come sono oggi i membri dei gruppi, chi ha segnalato o ha in carico l'oggetto e il pubblico di un
// oggetto riservato: la loro storia non si tiene.
func WhoCouldSee(ctx context.Context, tx pgx.Tx, a engine.Actor, ref, day string) (*History, error) {
	if !a.Has(rbac.TenantAdmin) && !a.Has(rbac.AccessReview) {
		return nil, engine.ErrForbidden
	}
	d, err := time.Parse(time.DateOnly, day)
	if err != nil {
		return nil, engine.InvalidCode("validation.reorg.date", "at", "indica la data")
	}
	at := d.Add(24*time.Hour - time.Second)
	var id string
	var unit *string
	var conf bool
	err = tx.QueryRow(ctx, `select e.id::text, case when exists (select from element_unit_history h where h.element_id = e.id and h.valid_to > $2)
		  then (select h.unit_id::text from element_unit_history h where h.element_id = e.id and h.valid_to > $2 order by h.valid_to limit 1)
		  else e.unit_id::text end, e.confidential_root_id is not null
		from elements e where (e.id::text = $1 or e.id = element_ref_id($1)) and e.deleted_at is null and e.created_at <= $2`, ref, at).Scan(&id, &unit, &conf)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	h := &History{At: day, Confidential: conf, Viewers: []Viewer{}}
	byMember := map[string]*Viewer{}
	add := func(member string, r Reason) {
		v := byMember[member]
		if v == nil {
			v = &Viewer{MemberID: member}
			byMember[member] = v
		}
		v.Reasons = append(v.Reasons, r)
	}
	if err := orgReaders(ctx, tx, at, add); err != nil {
		return nil, err
	}
	if err := elementReaders(ctx, tx, id, at, add); err != nil {
		return nil, err
	}
	if unit != nil {
		if err := unitReaders(ctx, tx, *unit, at, h, add); err != nil {
			return nil, err
		}
	}
	if err := shareReaders(ctx, tx, id, at, add); err != nil {
		return nil, err
	}
	return h, finish(ctx, tx, id, conf, byMember, h)
}

type addFunc func(member string, r Reason)

// orgReaders: chi aveva un ruolo d'organizzazione che legge tutto.
func orgReaders(ctx context.Context, tx pgx.Tx, at time.Time, add addFunc) error {
	return collect(ctx, tx, func(m, unit, role string) { add(m, Reason{Kind: "org_role", Role: role}) }, `
		select h.m::text, '', r.name from role_assignments ra
		join roles r on r.tenant_id = ra.tenant_id and r.id = ra.role_id
		cross join lateral (select ra.member_id where ra.member_id is not null
		  union select g.m from group_effective_members(ra.group_id) g(m) where ra.group_id is not null) h(m)
		where ra.unit_id is null and ra.element_id is null and ra.space_id is null and ra.discovery_id is null and ra.config_kind is null
		  and ra.valid_from <= $1 and coalesce(ra.expires_at, 'infinity') > $1
		  and r.permissions && array['*', 'tenant.admin', 'element.read']`, at)
}

// elementReaders: incarichi sull'oggetto, chi l'ha segnalato e chi lo ha in carico.
func elementReaders(ctx context.Context, tx pgx.Tx, id string, at time.Time, add addFunc) error {
	if err := collect(ctx, tx, func(m, unit, role string) { add(m, Reason{Kind: "element", Role: role}) }, `
		select h.m::text, '', r.name from role_assignments ra
		join roles r on r.tenant_id = ra.tenant_id and r.id = ra.role_id
		cross join lateral (select ra.member_id where ra.member_id is not null
		  union select g.m from group_effective_members(ra.group_id) g(m) where ra.group_id is not null) h(m)
		where ra.element_id = $2 and ra.valid_from <= $1 and coalesce(ra.expires_at, 'infinity') > $1`, at, id); err != nil {
		return err
	}
	return collect(ctx, tx, func(m, kind, _ string) { add(m, Reason{Kind: kind}) }, `
		select reporter_id::text, 'reporter', '' from elements where id = $1 and reporter_id is not null
		union all select assignee_id::text, 'assignee', '' from elements where id = $1 and assignee_id is not null`, id)
}

// unitReaders: chi copriva l'unità responsabile di allora, direttamente o da un'unità sopra con le
// sotto-unità; e se una di quelle unità era aperta.
func unitReaders(ctx context.Context, tx pgx.Tx, unit string, at time.Time, h *History, add addFunc) error {
	if err := tx.QueryRow(ctx, `select coalesce((select name from org_units where id = $1), ''),
		exists (select from unit_chain_at($1, $2) c join org_units_at($2) t on t.id = c.unit_id where t.visibility = 'open')`,
		unit, at).Scan(&h.Unit, &h.OpenToInternal); err != nil {
		return err
	}
	return collect(ctx, tx, func(m, unitName, kindRole string) { add(m, unitReason(unitName, kindRole)) }, `
		select r.member_id::text, u.name, r.kind || '|' || coalesce(r.role_name, '') from unit_readers_at(
		  array[$1::uuid], array(select unit_id from unit_chain_at($1, $2) where depth > 0), $2) r
		join org_units u on u.id = r.unit_id`, unit, at)
}

// shareReaders: chi copriva un'unità con cui l'oggetto (o un suo contenitore) era condiviso: l'unità stessa,
// una sotto di lei, o una sopra con le sotto-unità.
func shareReaders(ctx context.Context, tx pgx.Tx, id string, at time.Time, add addFunc) error {
	return collect(ctx, tx, func(m, unitName, _ string) { add(m, Reason{Kind: "share", Unit: unitName}) }, `
		with recursive up(id, parent_id) as (
		  select id, parent_id from elements where id = $1
		  union select e.id, e.parent_id from elements e join up on e.id = up.parent_id
		), shared as (
		  select distinct s.unit_id from element_shares s where s.element_id in (select id from up) and s.created_at <= $2
		)
		select distinct r.member_id::text, u.name, '' from shared s
		join org_units u on u.id = s.unit_id
		cross join lateral unit_readers_at(array(select unit_subtree_at(s.unit_id, $2)),
		  array(select unit_id from unit_chain_at(s.unit_id, $2) where depth > 0), $2) r`, id, at)
}

func unitReason(unitName, kindRole string) Reason {
	kind, role := kindRole, ""
	for i := range kindRole {
		if kindRole[i] == '|' {
			kind, role = kindRole[:i], kindRole[i+1:]
			break
		}
	}
	return Reason{Kind: kind, Unit: unitName, Role: role}
}

// finish filtra un oggetto riservato con il suo pubblico, aggiunge i nomi e ordina.
func finish(ctx context.Context, tx pgx.Tx, id string, conf bool, byMember map[string]*Viewer, h *History) error {
	ids := make([]string, 0, len(byMember))
	for m := range byMember {
		ids = append(ids, m)
	}
	rows, err := tx.Query(ctx, `select m.id::text, m.display_name from members m
		join elements e on e.id = $2
		where m.id = any($1::uuid[]) and (not $3 or conf_can_see(e.confidential_root_id, m.id))`, ids, id, conf)
	if err != nil {
		return err
	}
	var mid, name string
	if _, err := pgx.ForEachRow(rows, []any{&mid, &name}, func() error {
		v := byMember[mid]
		v.Name = name
		h.Viewers = append(h.Viewers, *v)
		return nil
	}); err != nil {
		return err
	}
	sort.Slice(h.Viewers, func(i, j int) bool { return h.Viewers[i].Name < h.Viewers[j].Name })
	return nil
}

func collect(ctx context.Context, tx pgx.Tx, fn func(a, b, c string), sql string, args ...any) error {
	rows, err := tx.Query(ctx, sql, args...)
	if err != nil {
		return err
	}
	var a, b, c string
	_, err = pgx.ForEachRow(rows, []any{&a, &b, &c}, func() error {
		fn(a, b, c)
		return nil
	})
	return err
}
