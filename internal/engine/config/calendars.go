package config

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"regia/internal/engine/internal/elementsql"

	"regia/internal/engine/core"
	"regia/internal/platform/audit"
	"regia/internal/platform/calendar"
	"regia/internal/platform/db"
)

// Calendari aziendali: lettura, salvataggio e anteprima (docs/development/company-calendar.md).
// Configura chi ha tenant.admin, finance.write o è responsabile dell'area «organization»
// (CanConfigure). Ogni salvataggio finisce nel registro di audit con la versione prima e dopo.

// CalendarView è un calendario con i suoi destinatari.
type CalendarView struct {
	*calendar.Calendar
	Links []calendar.Link `json:"links"`
	// Applies: a quante persone, team e unità si applica (senza contare chi ricade nel predefinito).
	Applies int `json:"applies"`
}

// CalendarList è l'elenco dei calendari: il predefinito per primo.
type CalendarList struct {
	Items   []CalendarView `json:"items"`
	CanEdit bool           `json:"can_edit"`
}

// CalendarInput è un calendario da salvare (o da vedere in anteprima).
type CalendarInput struct {
	Name     string             `json:"name"`
	Country  string             `json:"country"`
	National bool               `json:"national"`
	Week     []int              `json:"week"`
	Days     []calendar.Special `json:"days"`
	Links    []calendar.Link    `json:"links"`
}

// DefaultCalendarAlias è l'id che vale per il predefinito quando la sua riga non c'è ancora.
const DefaultCalendarAlias = "default"

// calendarProblem traduce un problema del calendario nell'errore di validazione corrispondente.
func calendarProblem(err error) error {
	var p *calendar.Problem
	if !errors.As(err, &p) {
		return err
	}
	switch p.Code {
	case "validation.calendar.name":
		return core.Required(p.Field, "%s", p.Msg)
	case "validation.calendar.name_long":
		return core.TooLong(p.Field, calendar.MaxNameLen, "%s", p.Msg)
	case "validation.calendar.day_date":
		return core.DateInvalid(p.Field, "%s", p.Msg)
	}
	return core.InvalidValue(p.Field, "%s", p.Msg)
}

func (in CalendarInput) build(id string, isDefault bool) (*calendar.Calendar, error) {
	c := &calendar.Calendar{ID: id, Name: in.Name, Country: in.Country, National: in.National, Week: slices.Clone(in.Week),
		Days: slices.Clone(in.Days), IsDefault: isDefault}
	if c.Days == nil {
		c.Days = []calendar.Special{}
	}
	if err := c.Prepare(); err != nil {
		return nil, calendarProblem(err)
	}
	slices.SortStableFunc(c.Days, func(a, b calendar.Special) int {
		if a.From != b.From {
			if a.From < b.From {
				return -1
			}
			return 1
		}
		if a.Kind != b.Kind {
			if a.Kind < b.Kind {
				return -1
			}
			return 1
		}
		return cmpStr(a.Name, b.Name)
	})
	return c, nil
}

func cmpStr(a, b string) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

// calendarLinks: i destinatari dei calendari, con il nome.
func calendarLinks(ctx context.Context, tx pgx.Tx) (map[string][]calendar.Link, error) {
	rows, err := elementsql.New(tx).ListCalendarLinks(ctx)
	if err != nil {
		return nil, err
	}
	out := map[string][]calendar.Link{}
	for _, r := range rows {
		out[r.CalendarID] = append(out[r.CalendarID], calendar.Link{Kind: r.Kind, ID: r.ID, Name: r.Name})
	}
	return out, nil
}

// loadCalendars legge tutti i calendari con i destinatari. Se il predefinito non ha ancora la
// sua riga ne compare uno virtuale con l'id «default».
func loadCalendars(ctx context.Context, tx pgx.Tx) ([]CalendarView, error) {
	set, err := calendar.Load(ctx, tx)
	if err != nil {
		return nil, err
	}
	links, err := calendarLinks(ctx, tx)
	if err != nil {
		return nil, err
	}
	all := set.All()
	if len(all) == 0 || !all[0].IsDefault {
		d := &calendar.Calendar{ID: DefaultCalendarAlias, Name: calendar.Default.Name, Country: "IT", National: true, Week: []int{1, 2, 3, 4, 5}, IsDefault: true, Days: []calendar.Special{}}
		if err := d.Prepare(); err != nil {
			return nil, err
		}
		all = append([]*calendar.Calendar{d}, all...)
	}
	out := make([]CalendarView, 0, len(all))
	for _, c := range all {
		if c.Days == nil {
			c.Days = []calendar.Special{}
		}
		l := links[c.ID]
		if l == nil {
			l = []calendar.Link{}
		}
		out = append(out, CalendarView{Calendar: c, Links: l, Applies: len(l)})
	}
	return out, nil
}

// ListCalendars elenca i calendari. Li può leggere chiunque sia nell'organizzazione.
func ListCalendars(ctx context.Context, tx pgx.Tx, actor core.Actor) (*CalendarList, error) {
	items, err := loadCalendars(ctx, tx)
	if err != nil {
		return nil, err
	}
	can, err := CanConfigure(ctx, tx, actor, AreaOrganization, "", "")
	if err != nil {
		return nil, err
	}
	return &CalendarList{Items: items, CanEdit: can}, nil
}

func viewByID(ctx context.Context, tx pgx.Tx, id string) (*CalendarView, error) {
	items, err := loadCalendars(ctx, tx)
	if err != nil {
		return nil, err
	}
	for i := range items {
		if items[i].ID == id {
			return &items[i], nil
		}
	}
	return nil, core.ErrNotFound
}

// checkLinks controlla i destinatari (esistono, nessun doppione) e li ripulisce dei nomi.
func checkLinks(ctx context.Context, tx pgx.Tx, links []calendar.Link) ([]calendar.Link, error) {
	out := make([]calendar.Link, 0, len(links))
	seen := map[string]bool{}
	if len(links) > 2000 {
		return nil, core.InvalidValue("links", "troppi destinatari")
	}
	for _, l := range links {
		if l.Kind == calendar.LinkTeam {
			l.Kind = calendar.LinkOrgUnit // un team è un'unità dell'albero
		}
		if l.Kind != calendar.LinkOrgUnit && l.Kind != calendar.LinkMember {
			return nil, core.InvalidValue("links", "tipo di destinatario non valido")
		}
		if !IsUUID(l.ID) {
			return nil, core.NotFound("links", l.Kind, "destinatario inesistente")
		}
		if seen[l.Kind+l.ID] {
			continue
		}
		seen[l.Kind+l.ID] = true
		ok, err := linkTargetExists(ctx, tx, l)
		if err != nil {
			return nil, err
		}
		if !ok {
			what := map[string]string{calendar.LinkOrgUnit: "unit", calendar.LinkMember: "member"}[l.Kind]
			return nil, core.NotFound("links", what, "destinatario inesistente")
		}
		out = append(out, calendar.Link{Kind: l.Kind, ID: l.ID})
	}
	return out, nil
}

// linkTargetExists dice se il destinatario (unità o persona non anonimizzata) esiste.
func linkTargetExists(ctx context.Context, tx pgx.Tx, l calendar.Link) (bool, error) {
	q := elementsql.New(tx)
	if l.Kind == calendar.LinkOrgUnit {
		return q.OrgUnitExists(ctx, l.ID)
	}
	return q.MemberIsLinkable(ctx, l.ID)
}

// CalendarMove è un destinatario che passa da un altro calendario a quello salvato.
type CalendarMove struct {
	CalendarID string `json:"calendar_id"`
	ID         string `json:"id"`
	Kind       string `json:"kind"`
}

// CalendarAudit è il contenuto del registro per un calendario salvato o eliminato.
type CalendarAudit struct {
	Before     *CalendarView  `json:"before"`
	After      *CalendarView  `json:"after"`
	Reassigned []CalendarMove `json:"reassigned,omitempty"`
}

// writeCalendar scrive la riga del calendario con i suoi giorni; un nome già usato è un doppione.
func writeCalendar(ctx context.Context, tx pgx.Tx, id string, c *calendar.Calendar, create bool) error {
	q := elementsql.New(tx)
	var err error
	if create {
		err = q.InsertCalendar(ctx, elementsql.InsertCalendarParams{ID: id, Name: c.Name, Country: c.Country, National: c.National, WorkWeekdays: int16s(c.Week)})
	} else {
		err = q.UpdateCalendar(ctx, elementsql.UpdateCalendarParams{ID: id, Name: c.Name, Country: c.Country, National: c.National, WorkWeekdays: int16s(c.Week)})
	}
	if err != nil {
		var pe *pgconn.PgError
		if errors.As(err, &pe) && pe.Code == "23505" {
			return core.Duplicate("name", "esiste già un calendario con questo nome")
		}
		return err
	}
	if err := q.DeleteCalendarDays(ctx, id); err != nil {
		return err
	}
	for _, d := range c.Days {
		if err := q.InsertCalendarDay(ctx, elementsql.InsertCalendarDayParams{ID: db.NewID(), CalendarID: id, Kind: d.Kind, Name: d.Name,
			DateFrom: d.From, DateTo: d.To, Yearly: d.Yearly}); err != nil {
			return err
		}
	}
	return nil
}

// replaceCalendarLinks sostituisce i destinatari; chi aveva un altro calendario lo lascia e viene elencato.
func replaceCalendarLinks(ctx context.Context, tx pgx.Tx, id string, links []calendar.Link) ([]CalendarMove, error) {
	q := elementsql.New(tx)
	if err := q.DeleteCalendarLinks(ctx, id); err != nil {
		return nil, err
	}
	var moved []CalendarMove
	for _, l := range links {
		var from []string
		var err error
		if l.Kind == calendar.LinkOrgUnit {
			if from, err = q.DetachUnitFromCalendars(ctx, l.ID); err == nil {
				err = q.InsertCalendarUnitLink(ctx, elementsql.InsertCalendarUnitLinkParams{ID: db.NewID(), CalendarID: id, OrgUnitID: l.ID})
			}
		} else {
			if from, err = q.DetachMemberFromCalendars(ctx, l.ID); err == nil {
				err = q.InsertCalendarMemberLink(ctx, elementsql.InsertCalendarMemberLinkParams{ID: db.NewID(), CalendarID: id, MemberID: l.ID})
			}
		}
		if err != nil {
			return nil, err
		}
		for _, f := range from {
			moved = append(moved, CalendarMove{CalendarID: f, Kind: l.Kind, ID: l.ID})
		}
	}
	return moved, nil
}

// SaveCalendar crea (id vuoto) o sostituisce un calendario. L'id «default» è il predefinito
// anche se la sua riga non esiste ancora. Un destinatario che aveva un altro calendario passa a
// questo: l'audit lo dice in «reassigned».
func SaveCalendar(ctx context.Context, tx pgx.Tx, actor core.Actor, id string, in CalendarInput) (*CalendarView, error) {
	if err := RequireConfigure(ctx, tx, actor, AreaOrganization, "", ""); err != nil {
		return nil, err
	}
	create := id == ""
	var before *CalendarView
	isDefault := false
	if !create {
		if id == DefaultCalendarAlias {
			var err error
			if id, err = calendar.EnsureDefault(ctx, tx); err != nil {
				return nil, err
			}
		}
		if !IsUUID(id) {
			return nil, core.ErrNotFound
		}
		var err error
		if before, err = viewByID(ctx, tx, id); err != nil {
			return nil, err
		}
		isDefault = before.IsDefault
	} else {
		id = db.NewID()
	}
	c, err := in.build(id, isDefault)
	if err != nil {
		return nil, err
	}
	links, err := checkLinks(ctx, tx, in.Links)
	if err != nil {
		return nil, err
	}
	if isDefault && len(links) > 0 {
		return nil, core.InvalidValue("links", "il calendario predefinito vale per chi non ha un altro calendario: non ha destinatari")
	}
	if err := writeCalendar(ctx, tx, id, c, create); err != nil {
		return nil, err
	}
	moved, err := replaceCalendarLinks(ctx, tx, id, links)
	if err != nil {
		return nil, err
	}
	after, err := viewByID(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	action := "calendar.update"
	if create {
		action = "calendar.create"
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: action, EntityType: "work_calendar", EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP},
		CalendarAudit{Before: before, After: after, Reassigned: moved}); err != nil {
		return nil, err
	}
	return after, nil
}

func int16s(w []int) []int16 {
	out := make([]int16, len(w))
	for i, d := range w {
		out[i] = int16(d)
	}
	return out
}

// DeleteCalendar toglie un calendario (non il predefinito): chi lo usava torna al predefinito.
func DeleteCalendar(ctx context.Context, tx pgx.Tx, actor core.Actor, id string) error {
	if err := RequireConfigure(ctx, tx, actor, AreaOrganization, "", ""); err != nil {
		return err
	}
	if !IsUUID(id) {
		return core.ErrNotFound
	}
	before, err := viewByID(ctx, tx, id)
	if err != nil {
		return err
	}
	if before.IsDefault {
		return core.InvalidValue("id", "il calendario predefinito non si elimina")
	}
	if err := elementsql.New(tx).DeleteCalendar(ctx, id); err != nil {
		return err
	}
	return audit.AppendPayload(ctx, tx, audit.Event{Action: "calendar.delete", EntityType: "work_calendar", EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, CalendarAudit{Before: before})
}

// CalendarPreview è un mese di un calendario non ancora salvato.
type CalendarPreview struct {
	Month    string              `json:"month"`
	Days     []calendar.MonthDay `json:"days"`
	Workdays int                 `json:"workdays"`
}

// PreviewCalendar calcola un mese (AAAA-MM) di una bozza, senza salvare niente né toccare i dati:
// può farlo chiunque sia nell'organizzazione (la pagina è leggibile da tutti).
func PreviewCalendar(_ context.Context, _ pgx.Tx, _ core.Actor, in CalendarInput, month string) (*CalendarPreview, error) {
	m, err := time.Parse("2006-01", month)
	if err != nil {
		return nil, core.DateInvalid("month", "mese non valido (AAAA-MM)")
	}
	c, err := in.build("", false)
	if err != nil {
		return nil, err
	}
	days := c.Month(m)
	n := 0
	for _, d := range days {
		if d.Workday {
			n++
		}
	}
	return &CalendarPreview{Month: month, Days: days, Workdays: n}, nil
}
