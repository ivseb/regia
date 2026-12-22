package release

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/devsecops/gate"
	"regia/internal/modules/devsecops/internal/releasesql"
	"regia/internal/modules/devsecops/plan"
	"regia/internal/platform/sqlval"
)

// Calendario dei change: in un intervallo di date i blocchi dei rilasci, le sedute del CAB e i
// change con la loro finestra, più i conflitti che un responsabile deve guardare: un change dentro un blocco,
// due change sulla stessa applicazione che si sovrappongono, un change normale senza una seduta prima della finestra.

// Tipi di conflitto.
const (
	ConflictBlackout = "blackout"   // il change cade in un blocco dei rilasci
	ConflictOverlap  = "overlap"    // due change sulla stessa applicazione si sovrappongono
	ConflictNoMeet   = "no_meeting" // change normale non autorizzato, senza una seduta del CAB prima della finestra
)

// kind degli organi che valgono come CAB nel calendario.
var cabKinds = []string{"cab", "cab_emergency"}

// CalendarBlackout è un blocco dei rilasci: condiviso (ha ID) o scritto in una regola del cancello (Source "rule").
type CalendarBlackout struct {
	ID           string   `json:"id,omitempty"` // vuoto per i blocchi che stanno dentro una regola del gate
	From         string   `json:"from"`
	To           string   `json:"to"`
	Label        string   `json:"label"`
	Environments []string `json:"environments"`
	Source       string   `json:"source"` // shared | rule
}

// CalendarMeeting è una seduta di un organo CAB nell'intervallo; Emergency indica il CAB ristretto.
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

// CalendarApp è un'applicazione toccata da un change del calendario.
type CalendarApp struct {
	ID   string `json:"id"`
	Code string `json:"code"`
	Name string `json:"name"`
}

// CalendarChange è un change che occupa una finestra nell'intervallo, con l'autorizzazione e le applicazioni.
type CalendarChange struct {
	ID           string        `json:"id"` // elemento
	Key          string        `json:"key"`
	Number       string        `json:"number,omitempty"`
	Title        string        `json:"title"`
	Phase        string        `json:"phase"`
	Class        string        `json:"class"` // standard | normal | emergency | ""
	Start        time.Time     `json:"start"`
	End          time.Time     `json:"end"`
	Authorized   bool          `json:"authorized"`
	Via          string        `json:"authorized_via,omitempty"`
	Applications []CalendarApp `json:"applications"`
}

// CalendarConflict segnala un problema tra change o con un blocco; Kind è uno dei Conflict* sopra.
type CalendarConflict struct {
	Kind     string   `json:"kind"`
	Changes  []string `json:"changes"` // chiavi degli elementi coinvolti
	Blackout string   `json:"blackout,omitempty"`
	Message  string   `json:"message"`
}

// Calendar è la risposta del calendario dei change per un intervallo di date.
type Calendar struct {
	From      string             `json:"from"`
	To        string             `json:"to"`
	Blackouts []CalendarBlackout `json:"blackouts"`
	Meetings  []CalendarMeeting  `json:"meetings"`
	Changes   []CalendarChange   `json:"changes"`
	Conflicts []CalendarConflict `json:"conflicts"`
	// Releases: i rilasci pianificati con il giorno o la finestra nell'intervallo (plan/release_window.go).
	Releases []plan.CalendarRelease `json:"releases"`
	// CanPlan: chi guarda può pianificare un rilascio (release manager, chi configura il DevSecOps).
	CanPlan bool `json:"can_plan"`
}

// fasi del change che non occupano più una finestra.
var changeEndedPhases = map[string]bool{"respinto": true, "annullato": true, "chiuso": true, "rollback eseguito": true, "consegnato all'esercizio": true}

// RuleBlackouts sono i blocchi scritti dentro le regole «finestra» dei gate, con l'ambiente.
func RuleBlackouts(ctx context.Context, tx pgx.Tx) ([]CalendarBlackout, error) {
	policies, err := gate.LoadPolicies(ctx, tx)
	if err != nil {
		return nil, err
	}
	out := []CalendarBlackout{}
	for _, pol := range policies {
		for _, r := range pol.Rules {
			if r.Kind != gate.RuleWindow || !r.Enabled {
				continue
			}
			var p gate.WindowParams
			if json.Unmarshal(r.Params, &p) != nil {
				continue
			}
			for _, b := range p.Blackouts {
				envs := []string{}
				if pol.Environment != gate.GateWildcard {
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
	cal := &Calendar{From: from, To: to, Blackouts: []CalendarBlackout{}, Meetings: []CalendarMeeting{}, Changes: []CalendarChange{}, Conflicts: []CalendarConflict{}, Releases: []plan.CalendarRelease{}}

	rel, err := plan.CalendarReleases(ctx, tx, start, end)
	if err != nil {
		return nil, err
	}
	cal.Releases = rel
	shared, err := plan.ListBlackouts(ctx, tx, from, to)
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

	meetings, err := releasesql.New(tx).CalendarMeetings(ctx, releasesql.CalendarMeetingsParams{Kinds: cabKinds, RangeStart: start, RangeEnd: end})
	if err != nil {
		return nil, err
	}
	cal.Meetings = make([]CalendarMeeting, len(meetings))
	for i, m := range meetings {
		cal.Meetings[i] = CalendarMeeting{ID: m.MID, BodyID: m.BodyID, Body: m.Name, Kind: m.Kind, Emergency: m.Kind != "cab", ScheduledAt: m.ScheduledAt, Status: m.Status, Items: int(m.Items)}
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
	rows, err := releasesql.New(tx).CalendarChangeElements(ctx, releasesql.CalendarChangeElementsParams{ClassKey: plan.FieldChangeClass, StartKey: plan.FieldChangeStart, EndKey: plan.FieldChangeEnd})
	if err != nil {
		return nil, err
	}
	type raw struct {
		CalendarChange
		class, st, en string
	}
	all := make([]raw, len(rows))
	for i, r := range rows {
		all[i] = raw{CalendarChange: CalendarChange{ID: r.EID, Key: sqlval.Deref(r.Ref), Title: r.Title, Phase: r.Phase, Number: r.Number, Authorized: r.Authorized, Via: r.Via},
			class: r.Class, st: r.WindowStart, en: r.WindowEnd}
	}
	out := []CalendarChange{}
	ids := []string{}
	for _, x := range all {
		s, e := plan.ParseFlexTime(x.st, false), plan.ParseFlexTime(x.en, true)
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
		x.Class, x.Start, x.End, x.Applications = plan.ClassOf(x.class), *s, *e, []CalendarApp{}
		out = append(out, x.CalendarChange)
		ids = append(ids, x.ID)
	}
	if len(out) == 0 {
		return out, nil
	}
	appRows, err := releasesql.New(tx).CalendarApplications(ctx, ids)
	if err != nil {
		return nil, err
	}
	apps := map[string][]CalendarApp{}
	for _, r := range appRows {
		apps[r.ChangeID] = append(apps[r.ChangeID], CalendarApp{ID: r.ApplicationID, Code: r.Code, Name: r.Title})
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
	out = append(out, blackoutConflicts(live, cal.Blackouts, loc)...)
	out = append(out, overlapConflicts(live)...)
	missing, err := missingCabConflicts(ctx, tx, live)
	if err != nil {
		return nil, err
	}
	return append(out, missing...), nil
}

func blackoutConflicts(live []CalendarChange, blackouts []CalendarBlackout, loc *time.Location) []CalendarConflict {
	var out []CalendarConflict
	day := func(t time.Time) string { return t.In(loc).Format(time.DateOnly) }
	for _, c := range live {
		for _, b := range blackouts {
			if day(c.Start) <= b.To && day(c.End) >= b.From {
				l := b.Label
				if l == "" {
					l = "blocco dei rilasci"
				}
				out = append(out, CalendarConflict{Kind: ConflictBlackout, Changes: []string{c.Key}, Blackout: l,
					Message: fmt.Sprintf("Il change %s cade nel blocco dei rilasci «%s» (dal %s al %s).", c.Key, l, gate.DayIT(b.From), gate.DayIT(b.To))})
				break
			}
		}
	}
	return out
}

func overlapConflicts(live []CalendarChange) []CalendarConflict {
	var out []CalendarConflict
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
	return out
}

func missingCabConflicts(ctx context.Context, tx pgx.Tx, live []CalendarChange) ([]CalendarConflict, error) {
	var out []CalendarConflict
	for _, c := range live {
		if c.Class != plan.ChangeClassNormal || c.Authorized {
			continue
		}
		covered, err := releasesql.New(tx).CabMeetingBefore(ctx, releasesql.CabMeetingBeforeParams{ChangeID: c.ID, Kinds: cabKinds, WindowStart: c.Start})
		if err != nil {
			return nil, err
		}
		if !covered {
			out = append(out, CalendarConflict{Kind: ConflictNoMeet, Changes: []string{c.Key},
				Message: fmt.Sprintf("Il change normale %s non è autorizzato e non c'è una seduta del CAB prima della sua finestra.", c.Key)})
		}
	}
	return out, nil
}
