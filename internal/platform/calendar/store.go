package calendar

import (
	"context"
	"errors"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/platform/db"
)

// Tipi di destinatario di un calendario.
const (
	LinkOrgUnit = "org_unit" // una sede o unità organizzativa (vale anche per le unità sotto)
	LinkTeam    = "team"
	LinkMember  = "member"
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
	byTeam   map[string]*Calendar
	byMember map[string]*Calendar
	// Albero e appartenenze: letti solo se almeno un calendario ha un destinatario.
	parent    map[string]string   // unità -> unità superiore
	unitsOf   map[string][]string // persona -> unità
	teamUnit  map[string]string   // team -> unità
	resolved  map[string]*Calendar
	hasLinks  bool
	populated bool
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

// ForTeam: calendario del team, poi della sua unità organizzativa (e delle superiori), poi il predefinito.
func (s *Set) ForTeam(teamID string) *Calendar {
	if s == nil || !s.hasLinks {
		return s.Default()
	}
	if c, ok := s.byTeam[teamID]; ok {
		return c
	}
	if u := s.teamUnit[teamID]; u != "" {
		if c := s.nearest([]string{u}); c != nil {
			return c
		}
	}
	return s.Default()
}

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
	s := &Set{cals: map[string]*Calendar{}, byOrg: map[string]*Calendar{}, byTeam: map[string]*Calendar{}, byMember: map[string]*Calendar{}}
	rows, err := tx.Query(ctx, `select id::text, name, country, national, work_weekdays::int[], is_default, updated_at from work_calendars order by is_default desc, lower(name)`)
	if err != nil {
		return nil, err
	}
	var order []*Calendar
	for rows.Next() {
		c := &Calendar{Days: []Special{}}
		var wk []int32
		if err := rows.Scan(&c.ID, &c.Name, &c.Country, &c.National, &wk, &c.IsDefault, &c.UpdatedAt); err != nil {
			rows.Close()
			return nil, err
		}
		for _, d := range wk {
			c.Week = append(c.Week, int(d))
		}
		order = append(order, c)
		s.cals[c.ID] = c
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	drows, err := tx.Query(ctx, `select calendar_id::text, id::text, kind, name, to_char(date_from, 'YYYY-MM-DD'), to_char(date_to, 'YYYY-MM-DD'), yearly
		from work_calendar_days order by date_from, id`)
	if err != nil {
		return nil, err
	}
	for drows.Next() {
		var cid string
		var d Special
		if err := drows.Scan(&cid, &d.ID, &d.Kind, &d.Name, &d.From, &d.To, &d.Yearly); err != nil {
			drows.Close()
			return nil, err
		}
		if c := s.cals[cid]; c != nil {
			c.Days = append(c.Days, d)
		}
	}
	drows.Close()
	if err := drows.Err(); err != nil {
		return nil, err
	}
	for _, c := range order {
		if err := c.Prepare(); err != nil {
			return nil, err
		}
		if c.IsDefault {
			s.def = c
		}
	}
	lrows, err := tx.Query(ctx, `select calendar_id::text, org_unit_id::text, team_id::text, member_id::text from work_calendar_links`)
	if err != nil {
		return nil, err
	}
	for lrows.Next() {
		var cid string
		var ou, tm, mb *string
		if err := lrows.Scan(&cid, &ou, &tm, &mb); err != nil {
			lrows.Close()
			return nil, err
		}
		c := s.cals[cid]
		if c == nil || c.IsDefault {
			continue
		}
		s.hasLinks = true
		switch {
		case ou != nil:
			s.byOrg[*ou] = c
		case tm != nil:
			s.byTeam[*tm] = c
		case mb != nil:
			s.byMember[*mb] = c
		}
	}
	lrows.Close()
	if err := lrows.Err(); err != nil {
		return nil, err
	}
	if s.hasLinks {
		if err := s.loadTree(ctx, tx); err != nil {
			return nil, err
		}
	}
	return s, nil
}

// loadTree legge le unità, l'appartenenza delle persone e quella dei team: servono solo se
// qualche calendario ha dei destinatari.
func (s *Set) loadTree(ctx context.Context, tx pgx.Tx) error {
	s.parent, s.unitsOf, s.teamUnit = map[string]string{}, map[string][]string{}, map[string]string{}
	if len(s.byOrg) > 0 {
		rows, err := tx.Query(ctx, `select id::text, parent_id::text from org_units where parent_id is not null`)
		if err != nil {
			return err
		}
		for rows.Next() {
			var id, p string
			if err := rows.Scan(&id, &p); err != nil {
				rows.Close()
				return err
			}
			s.parent[id] = p
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
	}
	if len(s.byOrg) > 0 {
		rows, err := tx.Query(ctx, `select x.member_id::text, x.org_unit_id::text from org_unit_members x
			join org_units u on u.tenant_id = x.tenant_id and u.id = x.org_unit_id order by lower(u.name), u.id`)
		if err != nil {
			return err
		}
		for rows.Next() {
			var m, u string
			if err := rows.Scan(&m, &u); err != nil {
				rows.Close()
				return err
			}
			s.unitsOf[m] = append(s.unitsOf[m], u)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		trows, err := tx.Query(ctx, `select id::text, org_unit_id::text from teams where org_unit_id is not null`)
		if err != nil {
			return err
		}
		for trows.Next() {
			var t, u string
			if err := trows.Scan(&t, &u); err != nil {
				trows.Close()
				return err
			}
			s.teamUnit[t] = u
		}
		trows.Close()
		return trows.Err()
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
	var id string
	err := tx.QueryRow(ctx, `select id::text from work_calendars where is_default`).Scan(&id)
	if err == nil {
		return id, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return "", err
	}
	id = db.NewID()
	_, err = tx.Exec(ctx, `insert into work_calendars (tenant_id, id, name, country, national, work_weekdays, is_default)
		values (app_tenant(), $1, 'Calendario aziendale', 'IT', true, '{1,2,3,4,5}', true)
		on conflict do nothing`, id)
	if err != nil {
		return "", err
	}
	err = tx.QueryRow(ctx, `select id::text from work_calendars where is_default`).Scan(&id)
	return id, err
}
