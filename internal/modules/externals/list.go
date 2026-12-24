package externals

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"regia/internal/engine"
	"regia/internal/modules/externals/internal/externalsql"
	"regia/internal/platform/modules"
	"regia/internal/platform/rbac"
)

// Filter restringe il censimento a un servizio o a ciò che usa un'applicazione (chiave o identificativo).
type Filter struct{ ID, Application string }

// List legge i servizi esterni. Chi non legge il catalogo vede solo quelli che lo riguardano.
func (s *Service) List(ctx context.Context, tx pgx.Tx, actor engine.Actor, f Filter) (*List, error) {
	r := reader{s: s, q: externalsql.New(tx), actor: actor}
	leads := false
	if actor.MemberID != "" {
		var err error
		if leads, err = r.q.LeadsTeam(ctx, actor.MemberID); err != nil {
			return nil, err
		}
	}
	if err := r.load(ctx, tx, f.ID); err != nil {
		return nil, err
	}
	out := &List{At: s.now().UTC(), Items: r.items, Areas: []Area{}, Manages: manages(actor), Registry: r.registry && r.readsRegistry()}
	out.Adds = out.Manages || leads
	reads := actor.Has(rbac.ElementRead) || out.Manages
	if !reads {
		out.Items = slices.DeleteFunc(out.Items, func(x Item) bool { return !x.Yours })
	}
	if f.Application != "" {
		// Nella scheda di un'applicazione aggiunge chi ne risponde, non chi guida un altro team.
		app, err := r.q.Application(ctx, f.Application)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, engine.ErrNotFound
		}
		if err != nil {
			return nil, err
		}
		out.Adds = out.Manages || actor.MemberID != "" && app.LeadID == actor.MemberID
		out.Items = slices.DeleteFunc(out.Items, func(x Item) bool {
			return !slices.ContainsFunc(x.Uses, func(u Use) bool { return u.Key == f.Application || u.ID == f.Application })
		})
	}
	if !reads && !leads && len(out.Items) == 0 {
		return nil, engine.ErrForbidden
	}
	out.Areas = areasOf(out.Items)
	return out, nil
}

// one rilegge un servizio dopo un cambiamento.
func (s *Service) one(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) (*Item, error) {
	r := reader{s: s, q: externalsql.New(tx), actor: actor}
	if err := r.load(ctx, tx, id); err != nil {
		return nil, err
	}
	if len(r.items) == 0 {
		return nil, engine.ErrNotFound
	}
	return &r.items[0], nil
}

type reader struct {
	s        *Service
	q        *externalsql.Queries
	actor    engine.Actor
	registry bool
	items    []Item
}

func (r *reader) readsRegistry() bool {
	return r.actor.Has(rbac.ProviderRead) || r.actor.Has(rbac.TenantAdmin)
}

type usage struct {
	uses          []Use
	hidden, inUse bool
	found, still  bool
	first, last   *time.Time
	gone          *time.Time
	loose         []string
}

func (r *reader) load(ctx context.Context, tx pgx.Tx, id string) error {
	off, err := modules.Off(ctx, tx)
	if err != nil {
		return err
	}
	r.registry = !off[modules.GRC]
	rows, err := r.q.Services(ctx, id)
	if err != nil {
		return err
	}
	used, err := r.usage(ctx, id)
	if err != nil {
		return err
	}
	deals := map[string]externalsql.ContractsRow{}
	if r.registry {
		list, err := r.q.Contracts(ctx)
		if err != nil {
			return err
		}
		for _, c := range list {
			deals[c.ProviderID] = c
		}
	}
	r.items = make([]Item, 0, len(rows))
	for _, row := range rows {
		u := used[row.ID]
		if u == nil {
			u = &usage{uses: []Use{}, loose: []string{}}
		}
		// Trovato solo in applicazioni che chi guarda non può vedere: non gli si dice neanche che esiste.
		if !row.RecordedAt.Valid && u.hidden && len(u.uses) == 0 && len(u.loose) == 0 {
			continue
		}
		r.items = append(r.items, r.item(row, u, deals))
	}
	return nil
}

func (r *reader) item(row externalsql.ServicesRow, u *usage, deals map[string]externalsql.ContractsRow) Item {
	me := r.actor.MemberID
	x := Item{ID: row.ID, Name: row.Name, Provider: row.Provider, Way: row.Way, Purpose: row.Purpose, People: row.People, DataLevel: row.DataLevel, Data: row.Data,
		Region: row.Region, OwnerID: row.OwnerID, Owner: row.Owner, Addresses: row.Addresses, Uses: u.uses, Hidden: u.hidden, Loose: u.loose,
		Found: u.found, StillFound: u.still, FirstFound: u.first, LastFound: u.last, Agreement: Agreement{Kind: row.Agreement, Ref: row.AgreementRef, Until: day(row.AgreementUntil)}}
	if !u.still {
		x.GoneAt = u.gone
	}
	if row.StatusAt.Valid {
		x.Status = &Note{By: row.StatusBy, At: moment(row.StatusAt), Text: row.StatusNote}
	}
	if len(row.Accepted) > 0 {
		x.Accepted = &Note{By: row.AcceptedBy, At: moment(row.AcceptedAt), Text: row.AcceptedNote}
	}
	asked := row.AskedToID != "" && !row.SettledAt.Valid
	if row.AskedAt.Valid {
		x.Ask = &Ask{To: row.AskedTo, ToYou: me != "" && row.AskedToID == me, By: row.AskedBy, At: moment(row.AskedAt), Message: row.AskedMessage, SettledAt: moment(row.SettledAt)}
	}
	x.link(deals[row.ProviderID])
	x.assess(row.Status, row.RecordedAt.Valid, u.inUse, row.Accepted, r.s.now())
	if !r.readsRegistry() && x.Agreement.FromRegistry {
		x.Agreement.Until = ""
	}
	if !r.readsRegistry() {
		x.Agreement.ProviderID, x.Agreement.Provider, x.Agreement.Contracts = "", "", 0
	}
	mine := me != "" && (row.OwnerID == me || asked && row.AskedToID == me || x.onlyMine())
	x.Edits = mine || manages(r.actor)
	x.Yours = mine || slices.ContainsFunc(x.Uses, func(u Use) bool { return u.Yours })
	return x
}

// onlyMine: nessuno ne risponde e lo usano solo applicazioni di chi guarda, quindi lo può descrivere senza chiedere. Se lo
// usa anche qualcun altro decide chi cura il censimento, perché ciò che si scrive vale per tutti.
func (x *Item) onlyMine() bool {
	return x.OwnerID == "" && !x.Hidden && len(x.Loose) == 0 && len(x.Uses) > 0 && !slices.ContainsFunc(x.Uses, func(u Use) bool { return !u.Yours })
}

// link legge l'accordo dal registro dei fornitori, se il servizio è collegato e là c'è almeno un contratto.
func (x *Item) link(c externalsql.ContractsRow) {
	if c.ProviderID == "" {
		return
	}
	x.Agreement.ProviderID, x.Agreement.Provider, x.Agreement.Contracts = c.ProviderID, c.Title, int(c.Contracts)
	if c.Contracts == 0 {
		return
	}
	x.Agreement.Kind, x.Agreement.Ref, x.Agreement.FromRegistry, x.Agreement.Until = "contract", "", true, c.Ends
	if c.OpenEnded {
		x.Agreement.Until = ""
	}
}

func (r *reader) usage(ctx context.Context, id string) (map[string]*usage, error) {
	areas, err := r.q.Areas(ctx)
	if err != nil {
		return nil, err
	}
	area := make(map[string]externalsql.AreasRow, len(areas))
	for _, a := range areas {
		area[a.TeamID] = a
	}
	rows, err := r.q.Uses(ctx, id)
	if err != nil {
		return nil, err
	}
	out := map[string]*usage{}
	at := func(id string) *usage {
		if out[id] == nil {
			out[id] = &usage{uses: []Use{}, loose: []string{}}
		}
		return out[id]
	}
	for _, row := range rows {
		u := at(row.ServiceID)
		found := row.Found > 0
		u.inUse = u.inUse || row.Declared || found
		u.seen(moment(row.FirstSeenAt), moment(row.LastSeenAt), moment(row.GoneAt), found)
		if !row.Visible {
			u.hidden = u.hidden || row.Declared || found
			continue
		}
		one := Use{ID: row.ID, Key: row.Ref, Title: row.Title, Criticality: row.Criticality, AreaID: area[row.TeamID].ID, Area: area[row.TeamID].Name, Lead: row.Lead,
			Yours: r.actor.MemberID != "" && row.LeadID == r.actor.MemberID, Declared: row.Declared, Found: found, Environments: row.Environments, LastFound: moment(row.LastSeenAt)}
		if !found {
			one.GoneAt = moment(row.GoneAt)
		}
		u.uses = append(u.uses, one)
	}
	loose, err := r.q.LooseSightings(ctx, id)
	if err != nil {
		return nil, err
	}
	for _, row := range loose {
		u := at(row.ServiceID)
		u.inUse, u.loose = true, append(u.loose, row.Name)
		u.seen(nil, moment(row.LastSeenAt), nil, true)
	}
	return out, nil
}

// seen aggiunge ciò che dicono i controlli su un'applicazione.
func (u *usage) seen(first, last, gone *time.Time, still bool) {
	u.found = u.found || last != nil
	u.still = u.still || still
	if first != nil && (u.first == nil || first.Before(*u.first)) {
		u.first = first
	}
	if last != nil && (u.last == nil || last.After(*u.last)) {
		u.last = last
	}
	if gone != nil && (u.gone == nil || gone.After(*u.gone)) {
		u.gone = gone
	}
}

func areasOf(items []Item) []Area {
	names := map[string]string{}
	for _, x := range items {
		for _, u := range x.Uses {
			if u.AreaID != "" {
				names[u.AreaID] = u.Area
			}
		}
	}
	out := make([]Area, 0, len(names))
	for id, name := range names {
		out = append(out, Area{ID: id, Name: name})
	}
	slices.SortFunc(out, func(a, b Area) int { return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)) })
	return out
}

func moment(t pgtype.Timestamptz) *time.Time {
	if !t.Valid {
		return nil
	}
	at := t.Time.UTC()
	return &at
}

func day(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.Format(time.DateOnly)
}
