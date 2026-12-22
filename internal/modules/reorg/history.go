package reorg

import (
	"context"
	"errors"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/reorg/internal/reorgsql"
	"regia/internal/platform/rbac"
	"regia/internal/platform/sqlval"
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
	target, err := reorgsql.New(tx).HistoryTarget(ctx, reorgsql.HistoryTargetParams{Ref: ref, At: at})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	id, unit, conf := target.ID, target.UnitID, target.Confidential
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
	rows, err := reorgsql.New(tx).OrgReaders(ctx, at)
	if err != nil {
		return err
	}
	for _, r := range rows {
		add(sqlval.Deref(r.Member), Reason{Kind: "org_role", Role: r.Role})
	}
	return nil
}

// elementReaders: incarichi sull'oggetto, chi l'ha segnalato e chi lo ha in carico.
func elementReaders(ctx context.Context, tx pgx.Tx, id string, at time.Time, add addFunc) error {
	q := reorgsql.New(tx)
	roles, err := q.ElementRoleReaders(ctx, reorgsql.ElementRoleReadersParams{ElementID: id, At: at})
	if err != nil {
		return err
	}
	for _, r := range roles {
		add(sqlval.Deref(r.Member), Reason{Kind: "element", Role: r.Role})
	}
	people, err := q.ElementPeopleReaders(ctx, id)
	if err != nil {
		return err
	}
	for _, p := range people {
		add(p.Member, Reason{Kind: p.Kind})
	}
	return nil
}

// unitReaders: chi copriva l'unità responsabile di allora, direttamente o da un'unità sopra con le
// sotto-unità; e se una di quelle unità era aperta.
func unitReaders(ctx context.Context, tx pgx.Tx, unit string, at time.Time, h *History, add addFunc) error {
	q := reorgsql.New(tx)
	open, err := q.UnitOpenness(ctx, reorgsql.UnitOpennessParams{Unit: unit, At: at})
	if err != nil {
		return err
	}
	h.Unit, h.OpenToInternal = open.UnitName, open.OpenToInternal
	rows, err := q.UnitReaders(ctx, reorgsql.UnitReadersParams{Unit: unit, At: at})
	if err != nil {
		return err
	}
	for _, r := range rows {
		add(r.Member, unitReason(r.UnitName, sqlval.Deref(r.KindRole)))
	}
	return nil
}

// shareReaders: chi copriva un'unità con cui l'oggetto (o un suo contenitore) era condiviso: l'unità stessa,
// una sotto di lei, o una sopra con le sotto-unità.
func shareReaders(ctx context.Context, tx pgx.Tx, id string, at time.Time, add addFunc) error {
	rows, err := reorgsql.New(tx).ShareReaders(ctx, reorgsql.ShareReadersParams{ID: id, At: at})
	if err != nil {
		return err
	}
	for _, r := range rows {
		add(r.Member, Reason{Kind: "share", Unit: r.UnitName})
	}
	return nil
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
	rows, err := reorgsql.New(tx).ViewerNames(ctx, reorgsql.ViewerNamesParams{Ids: ids, ElementID: id, Confidential: conf})
	if err != nil {
		return err
	}
	for _, r := range rows {
		v := byMember[r.ID]
		v.Name = r.DisplayName
		h.Viewers = append(h.Viewers, *v)
	}
	sort.Slice(h.Viewers, func(i, j int) bool { return h.Viewers[i].Name < h.Viewers[j].Name })
	return nil
}
