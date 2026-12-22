package calendar

import (
	"context"
	"errors"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/platform/calendar/internal/calendarsql"
	"regia/internal/platform/db"
)

// Tipi di destinatario di un calendario.
const (
	LinkOrgUnit = "org_unit" // una sede o unità organizzativa, team compresi (vale anche per le unità sotto)
	// LinkTeam è accettato in ingresso come sinonimo di LinkOrgUnit: un team è un'unità dell'albero.
	LinkTeam   = "team"
	LinkMember = "member"
)

// Link dice a chi si applica un calendario.
type Link struct {
	Kind string `json:"kind"`
	ID   string `json:"id"`
	Name string `json:"name,omitempty"`
}

// Set sono i calendari di un'organizzazione, letti una volta per richiesta, con tutto ciò che
// serve a trovare quello di una persona o di un team senza altre query per giorno.
type Set struct {
	def      *Calendar
	cals     map[string]*Calendar
	byOrg    map[string]*Calendar // unità organizzativa -> calendario
	byMember map[string]*Calendar
	// Albero e appartenenze: letti solo se almeno un calendario ha un destinatario.
	parent   map[string]string   // unità -> unità superiore
	unitsOf  map[string][]string // persona -> unità
	hasLinks bool
}

// DefaultSet: nessun calendario configurato (tutto sul predefinito).
func DefaultSet() *Set { return &Set{def: Default} }

// Default è il calendario predefinito dell'organizzazione (quello integrato se non ce n'è uno).
func (s *Set) Default() *Calendar {
	if s == nil || s.def == nil {
		return Default
	}
	return s.def
}

// Calendar dà il calendario con quell'id (nil se non c'è).
func (s *Set) Calendar(id string) *Calendar {
	if s == nil {
		return nil
	}
	return s.cals[id]
}

// All elenca i calendari, il predefinito per primo.
func (s *Set) All() []*Calendar {
	out := []*Calendar{}
	if s == nil {
		return out
	}
	if s.def != nil && s.def.ID != "" {
		out = append(out, s.def)
	}
	rest := make([]*Calendar, 0, len(s.cals))
	for _, c := range s.cals {
		if c != s.def {
			rest = append(rest, c)
		}
	}
	sortByName(rest)
	return append(out, rest...)
}

func sortByName(l []*Calendar) {
	sort.Slice(l, func(i, j int) bool { return strings.ToLower(l[i].Name) < strings.ToLower(l[j].Name) })
}

// ForOrgUnit: il calendario di un'unità, risalendo alle unità superiori; poi il predefinito.
func (s *Set) ForOrgUnit(unitID string) *Calendar {
	if s == nil || !s.hasLinks {
		return s.Default()
	}
	if c := s.nearest([]string{unitID}); c != nil {
		return c
	}
	return s.Default()
}

// nearest: tra le unità date (e i loro antenati) il calendario della più vicina.
func (s *Set) nearest(units []string) *Calendar {
	var best *Calendar
	bestDepth := 1 << 30
	for _, u := range units {
		seen := 0
		for cur := u; cur != "" && seen < 64; cur, seen = s.parent[cur], seen+1 {
			if c, ok := s.byOrg[cur]; ok {
				if seen < bestDepth {
					best, bestDepth = c, seen
				}
				break
			}
		}
	}
	return best
}

// ForTeam: calendario del team, che lo eredita risalendo l'albero delle unità; poi il predefinito.
func (s *Set) ForTeam(teamID string) *Calendar { return s.ForOrgUnit(teamID) }

// ForMember: calendario della persona, poi delle sue unità organizzative (la più vicina; a parità
// quella dell'unità col nome che viene prima), poi il predefinito.
func (s *Set) ForMember(memberID string) *Calendar {
	if s == nil || !s.hasLinks {
		return s.Default()
	}
	if c, ok := s.byMember[memberID]; ok {
		return c
	}
	if us := s.unitsOf[memberID]; len(us) > 0 {
		if c := s.nearest(us); c != nil {
			return c
		}
	}
	return s.Default()
}

// Load legge i calendari dell'organizzazione della transazione. Una sola lettura per richiesta:
// il resto sono ricerche in memoria. Senza righe nel database vale il calendario integrato.
func Load(ctx context.Context, tx pgx.Tx) (*Set, error) {
	s := &Set{cals: map[string]*Calendar{}, byOrg: map[string]*Calendar{}, byMember: map[string]*Calendar{}}
	q := calendarsql.New(tx)
	order, err := s.loadCalendars(ctx, q)
	if err != nil {
		return nil, err
	}
	days, err := q.ListCalendarDays(ctx)
	if err != nil {
		return nil, err
	}
	for _, d := range days {
		if c := s.cals[d.CalendarID]; c != nil {
			c.Days = append(c.Days, Special{ID: d.ID, Kind: d.Kind, Name: d.Name, From: d.DateFrom, To: d.DateTo, Yearly: d.Yearly})
		}
	}
	for _, c := range order {
		if err := c.Prepare(); err != nil {
			return nil, err
		}
		if c.IsDefault {
			s.def = c
		}
	}
	if err := s.loadLinks(ctx, q); err != nil {
		return nil, err
	}
	if s.hasLinks {
		if err := s.loadTree(ctx, q); err != nil {
			return nil, err
		}
	}
	return s, nil
}

// loadCalendars legge i calendari nell'ordine di lettura (il predefinito per primo).
func (s *Set) loadCalendars(ctx context.Context, q *calendarsql.Queries) ([]*Calendar, error) {
	rows, err := q.ListCalendars(ctx)
	if err != nil {
		return nil, err
	}
	order := make([]*Calendar, 0, len(rows))
	for _, r := range rows {
		c := &Calendar{ID: r.ID, Name: r.Name, Country: r.Country, National: r.National, IsDefault: r.IsDefault,
			UpdatedAt: r.UpdatedAt, Days: []Special{}}
		for _, d := range r.WorkWeekdays {
			c.Week = append(c.Week, int(d))
		}
		order = append(order, c)
		s.cals[c.ID] = c
	}
	return order, nil
}

// loadLinks legge a chi si applica ogni calendario non predefinito (unità o persona).
func (s *Set) loadLinks(ctx context.Context, q *calendarsql.Queries) error {
	links, err := q.ListCalendarLinks(ctx)
	if err != nil {
		return err
	}
	for _, l := range links {
		c := s.cals[l.CalendarID]
		if c == nil || c.IsDefault {
			continue
		}
		s.hasLinks = true
		switch {
		case l.OrgUnitID != nil:
			s.byOrg[*l.OrgUnitID] = c
		case l.MemberID != nil:
			s.byMember[*l.MemberID] = c
		}
	}
	return nil
}

// loadTree legge le unità e l'appartenenza delle persone: servono solo se qualche calendario
// ha dei destinatari.
func (s *Set) loadTree(ctx context.Context, q *calendarsql.Queries) error {
	s.parent, s.unitsOf = map[string]string{}, map[string][]string{}
	if len(s.byOrg) == 0 {
		return nil
	}
	parents, err := q.ListUnitParents(ctx)
	if err != nil {
		return err
	}
	for _, p := range parents {
		s.parent[p.ID] = p.ParentID
	}
	members, err := q.ListMemberUnits(ctx)
	if err != nil {
		return err
	}
	for _, m := range members {
		s.unitsOf[m.MemberID] = append(s.unitsOf[m.MemberID], m.UnitID)
	}
	return nil
}

// Provision crea il calendario predefinito di un'organizzazione nuova (la stessa riga che la
// migrazione 0170 crea per quelle esistenti). È un tenant.Provisioner.
func Provision(ctx context.Context, tx pgx.Tx, _ string) error {
	_, err := EnsureDefault(ctx, tx)
	return err
}

// EnsureDefault restituisce l'id del calendario predefinito, creandolo se manca (Italia,
// lunedì-venerdì, festività nazionali: come si comportava Regia prima dei calendari).
func EnsureDefault(ctx context.Context, tx pgx.Tx) (string, error) {
	q := calendarsql.New(tx)
	id, err := q.DefaultCalendarID(ctx)
	if err == nil {
		return id, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return "", err
	}
	if err = q.InsertDefaultCalendar(ctx, db.NewID()); err != nil {
		return "", err
	}
	return q.DefaultCalendarID(ctx)
}
