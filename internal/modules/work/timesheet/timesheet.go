package timesheet

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/work/core"
	"regia/internal/modules/work/internal/timesql"
	"regia/internal/modules/work/items"
	"regia/internal/modules/work/teams"
	"regia/internal/platform/audit"
	"regia/internal/platform/calendar"
	"regia/internal/platform/sqlval"
)

// Timesheet settimanale: una griglia
// giorni × elementi sopra le stesse work_logs delle ore rapide. Una cella è la somma delle
// ore della persona su quell'elemento in quel giorno; scriverla aggiorna o crea le
// registrazioni. Invio e approvazione del responsabile sono facoltativi, per tenant; un
// periodo chiuso non si scrive più, né dal timesheet né dalle ore rapide.

// TimeSettings sono le regole del tempo del tenant.
type TimeSettings struct {
	RequireApproval bool    `json:"require_approval"`
	ApproverMode    string  `json:"approver_mode"` // team_lead | member | admin
	ApproverID      *string `json:"approver_id"`
	Approver        *string `json:"approver"`
	LockedUntil     *string `json:"locked_until"`
	MaxDayMinutes   int     `json:"max_day_minutes"`
	CanEdit         bool    `json:"can_edit"`
}

func loadTimeSettings(ctx context.Context, tx pgx.Tx) (TimeSettings, error) {
	st := TimeSettings{ApproverMode: "team_lead", MaxDayMinutes: 960}
	r, err := timesql.New(tx).TimeSettings(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		return st, nil
	}
	if err != nil {
		return st, err
	}
	st.RequireApproval, st.ApproverMode, st.ApproverID, st.Approver, st.LockedUntil, st.MaxDayMinutes =
		r.RequireApproval, r.ApproverMode, r.ApproverID, r.Approver, r.LockedUntil, int(r.MaxDayMinutes)
	return st, nil
}

func canAdminTime(actor engine.Actor) bool {
	return actor.Has("tenant.admin") || actor.Has("finance.write")
}

// TimeSettings restituisce le regole del tempo.
func (s *Service) TimeSettings(ctx context.Context, tx pgx.Tx, actor engine.Actor) (*TimeSettings, error) {
	st, err := loadTimeSettings(ctx, tx)
	st.CanEdit = canAdminTime(actor)
	return &st, err
}

// TimeSettingsInput: i campi non indicati restano come sono.
type TimeSettingsInput struct {
	RequireApproval *bool   `json:"require_approval"`
	ApproverMode    *string `json:"approver_mode"`
	ApproverID      *string `json:"approver_id"`
	LockedUntil     *string `json:"locked_until"` // "" = nessun blocco
	MaxDayMinutes   *int    `json:"max_day_minutes"`
}

// SaveTimeSettings salva le regole (tenant.admin o finance.write).
func (s *Service) SaveTimeSettings(ctx context.Context, tx pgx.Tx, actor engine.Actor, in TimeSettingsInput) (*TimeSettings, error) {
	if !canAdminTime(actor) {
		return nil, engine.ErrForbidden
	}
	st, err := loadTimeSettings(ctx, tx)
	if err != nil {
		return nil, err
	}
	if in.RequireApproval != nil {
		st.RequireApproval = *in.RequireApproval
	}
	if in.ApproverMode != nil {
		if !slices.Contains([]string{"team_lead", "member", "admin"}, *in.ApproverMode) {
			return nil, engine.InvalidCode("validation.work.approver_mode", "approver_mode", "chi approva: il responsabile del team, una persona precisa o un amministratore")
		}
		st.ApproverMode = *in.ApproverMode
	}
	if in.ApproverID != nil {
		v := strings.TrimSpace(*in.ApproverID)
		st.ApproverID = nil
		if v != "" {
			st.ApproverID = &v
		}
	}
	if st.ApproverMode == "member" && st.ApproverID == nil {
		return nil, engine.Required("approver_id", "scegli la persona che approva")
	}
	if in.LockedUntil != nil {
		v := strings.TrimSpace(*in.LockedUntil)
		if v == "" {
			st.LockedUntil = nil
		} else {
			if _, err := time.Parse(time.DateOnly, v); err != nil {
				return nil, engine.InvalidCode("validation.date_invalid", "locked_until", "data non valida (AAAA-MM-GG)")
			}
			st.LockedUntil = &v
		}
	}
	if in.MaxDayMinutes != nil {
		if *in.MaxDayMinutes < 60 || *in.MaxDayMinutes > 1440 {
			return nil, engine.OutOfRange("max_day_minutes", 1, 24, "il massimo giornaliero è tra 1 e 24 ore")
		}
		st.MaxDayMinutes = *in.MaxDayMinutes
	}
	if err := timesql.New(tx).UpsertTimeSettings(ctx, timesql.UpsertTimeSettingsParams{RequireApproval: st.RequireApproval, ApproverMode: st.ApproverMode,
		ApproverID: st.ApproverID, LockedUntil: st.LockedUntil, MaxDayMinutes: int32(st.MaxDayMinutes), UpdatedBy: sqlval.OptionalString(actor.MemberID)}); err != nil {
		if strings.Contains(err.Error(), "foreign key") {
			return nil, engine.InvalidCode("validation.member_not_found", "approver_id", "persona inesistente")
		}
		return nil, err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "time.settings", EntityType: "tenant", EntityID: "",
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP},
		timeSettingsAudit{RequireApproval: st.RequireApproval, ApproverMode: st.ApproverMode, LockedUntil: st.LockedUntil}); err != nil {
		return nil, err
	}
	return s.TimeSettings(ctx, tx, actor)
}

// checkOpen: il giorno è scrivibile? No se è nel periodo chiuso o se la sua settimana è
// stata inviata o approvata.
func checkOpen(ctx context.Context, tx pgx.Tx, st TimeSettings, memberID string, day time.Time) error {
	if st.LockedUntil != nil {
		if lock, err := time.Parse(time.DateOnly, *st.LockedUntil); err == nil && !day.After(lock) {
			// La mappa porta i parametri di traduzione del messaggio: chiavi diverse per ogni codice d'errore.
			return engine.InvalidParams("validation.work.period_locked", "date", map[string]any{"date": lock.Format("02/01/2006")}, "il periodo fino al %s è chiuso: non si registrano più ore", lock.Format("02/01/2006"))
		}
	}
	status, err := timesql.New(tx).WeekStatus(ctx, timesql.WeekStatusParams{MemberID: memberID, Week: weekStart(day)})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	switch status {
	case "submitted":
		// Parametri di traduzione del messaggio, come sopra.
		return engine.InvalidParams("validation.work.week_submitted", "date", map[string]any{"date": day.Format("02/01/2006")}, "la settimana del %s è stata inviata: richiamala per modificarla", day.Format("02/01/2006"))
	case "approved":
		return engine.InvalidParams("validation.work.week_approved", "date", map[string]any{"date": day.Format("02/01/2006")}, "la settimana del %s è approvata: non si modifica più", day.Format("02/01/2006"))
	}
	return nil
}

func weekStart(t time.Time) time.Time {
	t = calendar.Day(t)
	return t.AddDate(0, 0, -((int(t.Weekday()) + 6) % 7))
}

func parseWeek(s string) (time.Time, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return weekStart(time.Now()), nil
	}
	d, err := time.Parse(time.DateOnly, s)
	if err != nil {
		return time.Time{}, engine.DateInvalid("week", "settimana non valida (AAAA-MM-GG)")
	}
	return weekStart(d), nil
}

// ---------------------------------------------------------------------------
// Lettura

// TSDay è un giorno della settimana.
type TSDay struct {
	Date     string `json:"date"`
	Workday  bool   `json:"workday"`
	Holiday  bool   `json:"holiday"`
	Absence  int    `json:"absence"`  // minuti di assenza
	Capacity int    `json:"capacity"` // minuti attesi (ore del giorno meno assenza; 0 nei festivi)
	Locked   bool   `json:"locked"`   // periodo chiuso
	Future   bool   `json:"future"`   // oltre domani: non si registra
	Total    int    `json:"total"`
}

// TSRow è una riga del timesheet: un elemento con i minuti di ogni giorno.
type TSRow struct {
	ID       string  `json:"id"`
	Key      string  `json:"key"`
	Title    string  `json:"title"`
	Type     string  `json:"type"`
	State    string  `json:"state"`
	Category string  `json:"category"`
	Days     [7]int  `json:"days"`
	Total    int     `json:"total"`
	Estimate *int64  `json:"estimate"` // minuti
	Logged   int64   `json:"logged"`   // minuti registrati da tutti, in totale
	Assigned bool    `json:"assigned"` // assegnato a questa persona
	Parent   *string `json:"parent,omitempty"`
}

// TSSuggestion è un elemento da aggiungere alla settimana.
type TSSuggestion struct {
	ID      string `json:"id"`
	Key     string `json:"key"`
	Title   string `json:"title"`
	Type    string `json:"type"`
	State   string `json:"state"`
	Minutes int    `json:"minutes"` // settimana scorsa
}

// Timesheet è la settimana di una persona.
type Timesheet struct {
	MemberID   string          `json:"member_id"`
	Member     string          `json:"member"`
	Mine       bool            `json:"mine"`
	Week       string          `json:"week"` // il lunedì
	Prev       string          `json:"prev"`
	Next       string          `json:"next"`
	Days       []TSDay         `json:"days"`
	Rows       []TSRow         `json:"rows"`
	Total      int             `json:"total"`
	Capacity   int             `json:"capacity"` // minuti attesi nella settimana
	Status     string          `json:"status"`   // draft | submitted | approved | rejected
	Comment    *string         `json:"comment"`
	DecidedBy  *string         `json:"decided_by"`
	SubmitTo   []string        `json:"submit_to"` // chi riceverà la richiesta
	Editable   bool            `json:"editable"`
	CanDecide  bool            `json:"can_decide"`
	Assigned   []TSSuggestion  `json:"assigned"`
	Previous   []TSSuggestion  `json:"previous"`
	Settings   TimeSettings    `json:"settings"`
	MaxDay     int             `json:"max_day"`
	PrevTotal  int             `json:"prev_total"`
	WeeklyHrs  float64         `json:"weekly_hours"`
	Absences   []teams.Absence `json:"absences"`
	CanLogHere bool            `json:"can_log"`
	// Correction: la richiesta di correzione in attesa sulla settimana approvata.
	Correction *TSCorrection `json:"correction"`
	// CanReopen: l'attore può riaprire la settimana approvata (o lasciarla chiusa).
	CanReopen bool `json:"can_reopen"`
	// LockContacts: a chi chiedere se un giorno è nel periodo chiuso.
	LockContacts []string `json:"lock_contacts"`
	// Projects: work package e attività di piano dei progetti in cui la persona lavora.
	Projects []TSSuggestion `json:"projects"`
}

// canSeeMember: la persona stessa, chi amministra il tempo o la finanza, il responsabile
// del suo team, chi è stato scelto per approvare.
func canSeeMember(ctx context.Context, tx pgx.Tx, actor engine.Actor, memberID string) (bool, error) {
	if memberID == actor.MemberID || canAdminTime(actor) || actor.Has("finance.read") {
		return true, nil
	}
	if ok, err := isApproverOf(ctx, tx, actor.MemberID, memberID); err != nil || ok {
		return ok, err
	}
	return isRequestApprover(ctx, tx, actor.MemberID, memberID, "")
}

// isApproverOf: chi decide le settimane della persona secondo le regole del tenant.
func isApproverOf(ctx context.Context, tx pgx.Tx, approver, memberID string) (bool, error) {
	if approver == memberID {
		return false, nil
	}
	st, err := loadTimeSettings(ctx, tx)
	if err != nil {
		return false, err
	}
	switch st.ApproverMode {
	case "member":
		return st.ApproverID != nil && *st.ApproverID == approver, nil
	case "admin":
		return false, nil
	}
	return timesql.New(tx).IsTeamLeadOf(ctx, timesql.IsTeamLeadOfParams{MemberID: memberID, Approver: approver})
}

// approverNames: chi riceverà l'invio della persona (per mostrarlo prima di inviare).
func approverNames(ctx context.Context, tx pgx.Tx, st TimeSettings, memberID string) ([]string, error) {
	var out []string
	var err error
	q := timesql.New(tx)
	switch st.ApproverMode {
	case "member":
		if st.ApproverID == nil || *st.ApproverID == memberID {
			return []string{}, nil
		}
		out, err = q.MemberNames(ctx, *st.ApproverID)
	case "admin":
		return []string{"un amministratore"}, nil
	default:
		out, err = q.TeamLeadNames(ctx, memberID)
	}
	if err != nil {
		return nil, err
	}
	if len(out) == 0 {
		out = []string{"un amministratore"}
	}
	return out, nil
}

// GetTimesheet restituisce la settimana di una persona (memberID vuoto = l'attore).
func (s *Service) GetTimesheet(ctx context.Context, tx pgx.Tx, actor engine.Actor, weekS, memberID string) (*Timesheet, error) {
	// Il proprio foglio lo apre chiunque legga almeno in un'unità; quello degli altri lo decide canSeeMember.
	if !actor.HasSomewhere("element.read") {
		return nil, engine.ErrForbidden
	}
	week, err := parseWeek(weekS)
	if err != nil {
		return nil, err
	}
	if memberID == "" {
		memberID = actor.MemberID
	}
	if ok, err := canSeeMember(ctx, tx, actor, memberID); err != nil || !ok {
		return nil, core.FirstErr(err, engine.ErrForbidden)
	}
	st, err := loadTimeSettings(ctx, tx)
	if err != nil {
		return nil, err
	}
	st.CanEdit = canAdminTime(actor)
	out := &Timesheet{MemberID: memberID, Mine: memberID == actor.MemberID, Week: week.Format(time.DateOnly),
		Prev: week.AddDate(0, 0, -7).Format(time.DateOnly), Next: week.AddDate(0, 0, 7).Format(time.DateOnly),
		Days: make([]TSDay, 7), Rows: []TSRow{}, Assigned: []TSSuggestion{}, Previous: []TSSuggestion{}, Settings: st,
		MaxDay: st.MaxDayMinutes, Absences: []teams.Absence{}, SubmitTo: []string{}, Status: "draft", LockContacts: []string{}, Projects: []TSSuggestion{}}
	q := timesql.New(tx)
	person, err := q.MemberHours(ctx, memberID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	out.Member, out.WeeklyHrs = person.DisplayName, person.WeeklyHours
	// Giorni, capacità e assenze.
	absences, err := teams.AbsencesOf(ctx, tx, memberID, week, week.AddDate(0, 0, 6))
	if err != nil {
		return nil, err
	}
	out.Absences = absences
	var lock time.Time
	if st.LockedUntil != nil {
		lock, _ = time.Parse(time.DateOnly, *st.LockedUntil)
	}
	if err := fillTimesheetDays(ctx, tx, out, week, memberID, lock); err != nil {
		return nil, err
	}
	if err := s.fillWeekStatus(ctx, tx, actor, q, out, st, week, memberID, lock); err != nil {
		return nil, err
	}
	idx, err := loadWeekRows(ctx, q, out, week)
	if err != nil {
		return nil, err
	}
	if !out.Mine {
		return out, nil
	}
	if err := loadSuggestions(ctx, tx, out, week, idx); err != nil {
		return nil, err
	}
	return out, nil
}

// fillTimesheetDays compila i sette giorni della settimana con capacità, festività, blocchi e assenze.
func fillTimesheetDays(ctx context.Context, tx pgx.Tx, out *Timesheet, week time.Time, memberID string, lock time.Time) error {
	limit := calendar.Day(time.Now()).AddDate(0, 0, 1)
	// Il calendario della persona (sua sede o predefinito): giorni lavorativi, festività, chiusure.
	cals, err := calendar.Load(ctx, tx)
	if err != nil {
		return err
	}
	cal := cals.ForMember(memberID)
	perDay := out.WeeklyHrs * 60 / float64(cal.Nominal())
	for i := range out.Days {
		d := week.AddDate(0, 0, i)
		why, _ := cal.Why(d)
		day := TSDay{Date: d.Format(time.DateOnly), Workday: cal.WeekDay(d) || why == calendar.KindWorking,
			Holiday: cal.Holiday(d)}
		day.Locked = !lock.IsZero() && !d.After(lock)
		day.Future = d.After(limit)
		if cal.Workday(d) {
			day.Absence = teams.AbsenceMinutes(out.Absences, d, int(perDay))
			day.Capacity = max(int(perDay)-day.Absence, 0)
		}
		out.Days[i] = day
		out.Capacity += day.Capacity
	}
	return nil
}

// fillWeekStatus compila stato, destinatari dell'invio, possibilità di decidere o riaprire e contatti del blocco.
func (s *Service) fillWeekStatus(ctx context.Context, tx pgx.Tx, actor engine.Actor, q *timesql.Queries, out *Timesheet, st TimeSettings, week time.Time, memberID string, lock time.Time) error {
	var err error
	// Stato della settimana.
	header, err := q.WeekHeader(ctx, timesql.WeekHeaderParams{MemberID: memberID, Week: week})
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	if err == nil {
		out.Status, out.Comment, out.DecidedBy = header.Status, header.Comment, header.DecidedBy
	}
	out.Editable = out.Mine && (out.Status == "draft" || out.Status == "rejected")
	if out.Mine && st.RequireApproval {
		if out.SubmitTo, err = approverNames(ctx, tx, st, memberID); err != nil {
			return err
		}
	}
	if out.Status == "submitted" { // la propria: solo a chi amministra, d'ufficio (mayDecideWeek)
		if out.CanDecide, err = mayDecideWeek(ctx, tx, actor, memberID, out.Week); err != nil {
			return err
		}
	}
	if out.Status == "approved" {
		if out.Correction, err = correctionOf(ctx, tx, memberID, out.Week); err != nil {
			return err
		}
		if out.CanReopen, err = mayReopen(ctx, tx, actor, memberID, out.Week); err != nil {
			return err
		}
	}
	if !lock.IsZero() && !week.After(lock) {
		if out.LockContacts, err = lockContacts(ctx, tx); err != nil {
			return err
		}
	}
	return nil
}

// loadWeekRows riempie le righe della griglia: gli elementi con ore in settimana, con i minuti
// di ogni giorno. Restituisce la posizione di ogni elemento nelle righe.
func loadWeekRows(ctx context.Context, q *timesql.Queries, out *Timesheet, week time.Time) (map[string]int, error) {
	rows, err := q.WeekRows(ctx, timesql.WeekRowsParams{Week: week, MemberID: out.MemberID, EstimateField: core.FieldEstimate})
	if err != nil {
		return nil, err
	}
	idx := map[string]int{}
	for _, r := range rows {
		i, ok := idx[r.ID]
		if !ok {
			i = len(out.Rows)
			idx[r.ID] = i
			out.Rows = append(out.Rows, TSRow{ID: r.ID, Key: r.Key, Title: r.Title, Type: r.Type, State: r.State, Category: r.Category,
				Assigned: r.Assigned, Parent: r.Parent, Estimate: r.Estimate, Logged: r.Logged})
		}
		if r.Day >= 0 && r.Day < 7 {
			mins := int(r.Minutes)
			out.Rows[i].Days[r.Day] += mins
			out.Rows[i].Total += mins
			out.Days[r.Day].Total += mins
			out.Total += mins
		}
	}
	return idx, nil
}

// loadSuggestions propone ciò che non è ancora in griglia: il lavoro assegnato e ancora aperto, le voci
// di piano dei progetti in cui lavora la persona e ciò su cui ha lavorato la settimana scorsa.
func loadSuggestions(ctx context.Context, tx pgx.Tx, out *Timesheet, week time.Time, idx map[string]int) error {
	q := timesql.New(tx)
	assigned, err := q.AssignedOpen(ctx, &out.MemberID)
	if err != nil {
		return err
	}
	for _, a := range assigned {
		if _, ok := idx[a.ID]; !ok {
			out.Assigned = append(out.Assigned, TSSuggestion{ID: a.ID, Key: a.Key, Title: a.Title, Type: a.Type, State: a.State})
		}
	}
	plan, err := items.PlanItemsOf(ctx, tx, out.MemberID)
	if err != nil {
		return err
	}
	for _, p := range plan {
		if _, ok := idx[p.ID]; !ok {
			out.Projects = append(out.Projects, TSSuggestion{ID: p.ID, Key: p.Key, Title: p.Title, Type: p.Type, State: p.State})
		}
	}
	prev, err := q.WorkedLastWeek(ctx, timesql.WorkedLastWeekParams{MemberID: out.MemberID, Week: week})
	if err != nil {
		return err
	}
	for _, p := range prev {
		minutes := int(p.Minutes)
		out.PrevTotal += minutes
		if _, ok := idx[p.ID]; !ok {
			out.Previous = append(out.Previous, TSSuggestion{ID: p.ID, Key: p.Key, Title: p.Title, Type: p.Type, State: p.State, Minutes: minutes})
		}
	}
	return nil
}

// ---------------------------------------------------------------------------
// Scrittura delle celle
