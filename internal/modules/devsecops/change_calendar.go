package devsecops

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// Calendario dei change (ondata 3): in un intervallo di date i blocchi dei rilasci, le sedute del CAB e i
// change con la loro finestra, più i conflitti che un responsabile deve guardare: un change dentro un blocco,
// due change sulla stessa applicazione che si sovrappongono, un change normale senza una seduta prima della finestra.

// Tipi di conflitto.
const (
	ConflictBlackout = "blackout"   // il change cade in un blocco dei rilasci
	ConflictOverlap  = "overlap"    // due change sulla stessa applicazione si sovrappongono
	ConflictNoMeet   = "no_meeting" // change normale non autorizzato, senza una seduta del CAB prima della finestra
)

// kind degli organi che valgono come CAB nel calendario.
var cabKinds = []string{"cab", "cab_emergency", "cab_emergenza"}

type CalendarBlackout struct {
	ID           string   `json:"id,omitempty"` // vuoto per i blocchi che stanno dentro una regola del gate
	From         string   `json:"from"`
	To           string   `json:"to"`
	Label        string   `json:"label"`
	Environments []string `json:"environments"`
	Source       string   `json:"source"` // shared | rule
}

type CalendarMeeting struct {
	ID          string    `json:"id"`
	BodyID      string    `json:"body_id"`
	Body        string    `json:"body"`
	Kind        string    `json:"kind"`
	Emergency   bool      `json:"emergency"` // CAB ristretto, per le emergenze
	ScheduledAt time.Time `json:"scheduled_at"`
	Status      string    `json:"status"`
	Items       int       `json:"items"`
}

type CalendarApp struct {
	ID   string `json:"id"`
	Code string `json:"code"`
	Name string `json:"name"`
}

type CalendarChange struct {
	ID           string        `json:"id"` // elemento
	Key          string        `json:"key"`
	Number       string        `json:"number,omitempty"`
	Title        string        `json:"title"`
	Phase        string        `json:"phase"`
	Class        string        `json:"class"` // standard | normale | emergenza | ""
	Start        time.Time     `json:"start"`
	End          time.Time     `json:"end"`
	Authorized   bool          `json:"authorized"`
	Via          string        `json:"authorized_via,omitempty"`
	Applications []CalendarApp `json:"applications"`
}

type CalendarConflict struct {
	Kind     string   `json:"kind"`
	Changes  []string `json:"changes"` // chiavi degli elementi coinvolti
	Blackout string   `json:"blackout,omitempty"`
	Message  string   `json:"message"`
}

type Calendar struct {
	From      string             `json:"from"`
	To        string             `json:"to"`
	Blackouts []CalendarBlackout `json:"blackouts"`
	Meetings  []CalendarMeeting  `json:"meetings"`
	Changes   []CalendarChange   `json:"changes"`
	Conflicts []CalendarConflict `json:"conflicts"`
	// Releases: i rilasci pianificati con il giorno o la finestra nell'intervallo (rilasci_finestra.go).
	Releases []CalendarRelease `json:"releases"`
	// CanPlan: chi guarda può pianificare un rilascio (release manager, chi configura il DevSecOps).
	CanPlan bool `json:"can_plan"`
}

// fasi del change che non occupano più una finestra.
var changeEndedPhases = map[string]bool{"respinto": true, "annullato": true, "chiuso": true, "rollback eseguito": true, "consegnato all'esercizio": true}

// RuleBlackouts sono i blocchi scritti dentro le regole «finestra» dei gate, con l'ambiente.
func RuleBlackouts(ctx context.Context, tx pgx.Tx) ([]CalendarBlackout, error) {
	policies, err := loadPolicies(ctx, tx)
	if err != nil {
		return nil, err
	}
	out := []CalendarBlackout{}
	for _, pol := range policies {
		for _, r := range pol.Rules {
			if r.Kind != RuleWindow || !r.Enabled {
				continue
			}
			var p windowParams
			if json.Unmarshal(r.Params, &p) != nil {
				continue
			}
			for _, b := range p.Blackouts {
				envs := []string{}
				if pol.Environment != gateWildcard {
					envs = []string{pol.Environment}
				}
				out = append(out, CalendarBlackout{From: b.From, To: b.To, Label: b.Label, Environments: envs, Source: "rule"})
			}
		}
	}
	return out, nil
}

// ChangeCalendar costruisce il calendario dei change tra due date (AAAA-MM-GG, estremi compresi).
func (s *Service) ChangeCalendar(ctx context.Context, tx pgx.Tx, from, to string) (*Calendar, error) {
	loc, _ := time.LoadLocation("Europe/Rome")
	f, e1 := time.ParseInLocation(time.DateOnly, from, loc)
	t, e2 := time.ParseInLocation(time.DateOnly, to, loc)
	if e1 != nil || e2 != nil || t.Before(f) || t.Sub(f) > 370*24*time.Hour {
		return nil, fmt.Errorf("intervallo non valido: da %q a %q", from, to)
	}
	start, end := f, t.AddDate(0, 0, 1)
	cal := &Calendar{From: from, To: to, Blackouts: []CalendarBlackout{}, Meetings: []CalendarMeeting{}, Changes: []CalendarChange{}, Conflicts: []CalendarConflict{}, Releases: []CalendarRelease{}}

	rel, err := calendarReleases(ctx, tx, start, end)
	if err != nil {
		return nil, err
	}
	cal.Releases = rel
	shared, err := ListBlackouts(ctx, tx, from, to)
	if err != nil {
		return nil, err
	}
	for _, b := range shared {
		cal.Blackouts = append(cal.Blackouts, CalendarBlackout{ID: b.ID, From: b.From, To: b.To, Label: b.Label, Environments: b.Environments, Source: "shared"})
	}
	rule, err := RuleBlackouts(ctx, tx)
	if err != nil {
		return nil, err
	}
	for _, b := range rule {
		if b.To >= from && b.From <= to {
			cal.Blackouts = append(cal.Blackouts, b)
		}
	}
	sort.SliceStable(cal.Blackouts, func(i, j int) bool { return cal.Blackouts[i].From < cal.Blackouts[j].From })

	rows, err := tx.Query(ctx, `select m.id::text, b.id::text, b.name, b.kind, m.scheduled_at, m.status,
			(select count(*) from meeting_items i where i.tenant_id = m.tenant_id and i.meeting_id = m.id)
		from meetings m join governance_bodies b on b.tenant_id = m.tenant_id and b.id = m.body_id
		where b.kind = any($1) and m.status <> 'cancelled' and m.scheduled_at >= $2 and m.scheduled_at < $3
		order by m.scheduled_at`, cabKinds, start, end)
	if err != nil {
		return nil, err
	}
	cal.Meetings, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (CalendarMeeting, error) {
		var m CalendarMeeting
		err := r.Scan(&m.ID, &m.BodyID, &m.Body, &m.Kind, &m.ScheduledAt, &m.Status, &m.Items)
		m.Emergency = m.Kind != "cab"
		return m, err
	})
	if err != nil {
		return nil, err
	}

	if cal.Changes, err = calendarChanges(ctx, tx, start, end); err != nil {
		return nil, err
	}
	if cal.Conflicts, err = s.calendarConflicts(ctx, tx, cal, loc); err != nil {
		return nil, err
	}
	return cal, nil
}

// calendarChanges legge i change (elementi di tipo «change») con una finestra che tocca l'intervallo.
func calendarChanges(ctx context.Context, tx pgx.Tx, start, end time.Time) ([]CalendarChange, error) {
	rows, err := tx.Query(ctx, `select e.id::text, e.ref, e.title, coalesce(st.name, ''), coalesce(o.name, e.fields->>'`+FieldChangeClass+`', ''),
			coalesce(e.fields->>'`+FieldChangeStart+`', ''), coalesce(e.fields->>'`+FieldChangeEnd+`', ''),
			coalesce(c.number, ''), c.authorized_at is not null, coalesce(c.authorized_via, '')
		from elements e
		join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id and t.key = 'change'
		left join options st on st.tenant_id = e.tenant_id and st.id = e.state_id
		left join options o on o.tenant_id = e.tenant_id and o.id::text = e.fields->>'`+FieldChangeClass+`'
		left join changes c on c.tenant_id = e.tenant_id and c.element_id = e.id
		where e.deleted_at is null and e.fields ? '`+FieldChangeStart+`'
			and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
		order by e.fields->>'`+FieldChangeStart+`', e.ref`)
	if err != nil {
		return nil, err
	}
	type raw struct {
		CalendarChange
		class, st, en string
	}
	all, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (raw, error) {
		var x raw
		err := r.Scan(&x.ID, &x.Key, &x.Title, &x.Phase, &x.class, &x.st, &x.en, &x.Number, &x.Authorized, &x.Via)
		return x, err
	})
	if err != nil {
		return nil, err
	}
	out := []CalendarChange{}
	ids := []string{}
	for _, x := range all {
		s, e := parseFlexTime(x.st, false), parseFlexTime(x.en, true)
		if s == nil {
			continue
		}
		if e == nil || !e.After(*s) { // senza fine, o fine sbagliata: un'ora
			end := s.Add(time.Hour)
			e = &end
		}
		if !e.After(start) || !s.Before(end) {
			continue
		}
		x.Class, x.Start, x.End, x.Applications = classOf(x.class), *s, *e, []CalendarApp{}
		out = append(out, x.CalendarChange)
		ids = append(ids, x.ID)
	}
	if len(out) == 0 {
		return out, nil
	}
	arows, err := tx.Query(ctx, `select distinct r.source_id::text, a.element_id::text, coalesce(a.code, ''), ae.title
		from relations r join ext_application a on a.tenant_id = r.tenant_id and a.element_id = r.target_id
		join elements ae on ae.tenant_id = a.tenant_id and ae.id = a.element_id
		where r.source_id::text = any($1) order by 3`, ids)
	if err != nil {
		return nil, err
	}
	apps := map[string][]CalendarApp{}
	var src string
	var a CalendarApp
	if _, err := pgx.ForEachRow(arows, []any{&src, &a.ID, &a.Code, &a.Name}, func() error {
		apps[src] = append(apps[src], a)
		return nil
	}); err != nil {
		return nil, err
	}
	for i := range out {
		if l := apps[out[i].ID]; l != nil {
			out[i].Applications = l
		}
	}
	return out, nil
}

func (s *Service) calendarConflicts(ctx context.Context, tx pgx.Tx, cal *Calendar, loc *time.Location) ([]CalendarConflict, error) {
	out := []CalendarConflict{}
	live := []CalendarChange{}
	for _, c := range cal.Changes {
		if !changeEndedPhases[strings.ToLower(c.Phase)] {
			live = append(live, c)
		}
	}
	day := func(t time.Time) string { return t.In(loc).Format(time.DateOnly) }
	for _, c := range live {
		for _, b := range cal.Blackouts {
			if day(c.Start) <= b.To && day(c.End) >= b.From {
				l := b.Label
				if l == "" {
					l = "blocco dei rilasci"
				}
				out = append(out, CalendarConflict{Kind: ConflictBlackout, Changes: []string{c.Key}, Blackout: l,
					Message: fmt.Sprintf("Il change %s cade nel blocco dei rilasci «%s» (dal %s al %s).", c.Key, l, dayIT(b.From), dayIT(b.To))})
				break
			}
		}
	}
	for i := range live {
		for j := i + 1; j < len(live); j++ {
			a, b := live[i], live[j]
			if !a.Start.Before(b.End) || !b.Start.Before(a.End) {
				continue
			}
			for _, x := range a.Applications {
				shared := false
				for _, y := range b.Applications {
					shared = shared || x.ID == y.ID
				}
				if shared {
					name := x.Code
					if name == "" {
						name = x.Name
					}
					out = append(out, CalendarConflict{Kind: ConflictOverlap, Changes: []string{a.Key, b.Key},
						Message: fmt.Sprintf("I change %s e %s si sovrappongono sull'applicazione %s.", a.Key, b.Key, name)})
					break
				}
			}
		}
	}
	for _, c := range live {
		if c.Class != ChangeClassNormal || c.Authorized {
			continue
		}
		var ok bool
		err := tx.QueryRow(ctx, `select exists (select 1 from meeting_items i join meetings m on m.tenant_id = i.tenant_id and m.id = i.meeting_id
				join governance_bodies b on b.tenant_id = m.tenant_id and b.id = m.body_id
				where i.element_id::text = $1 and m.status <> 'cancelled' and b.kind = any($2))
			or exists (select 1 from meetings m join governance_bodies b on b.tenant_id = m.tenant_id and b.id = m.body_id
				where b.kind = any($2) and m.status = 'planned' and m.scheduled_at >= now() and m.scheduled_at <= $3)`,
			c.ID, cabKinds, c.Start).Scan(&ok)
		if err != nil {
			return nil, err
		}
		if !ok {
			out = append(out, CalendarConflict{Kind: ConflictNoMeet, Changes: []string{c.Key},
				Message: fmt.Sprintf("Il change normale %s non è autorizzato e non c'è una seduta del CAB prima della sua finestra.", c.Key)})
		}
	}
	return out, nil
}
