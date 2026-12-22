package work

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/work/internal/timesql"
	"regia/internal/platform/audit"
	"regia/internal/platform/calendar"
	"regia/internal/platform/sqlval"
)

import (
	"fmt"
	"regia/internal/engine/approval"
	"regia/internal/engine/notify"
	"regia/internal/platform/db"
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
	MemberID   string         `json:"member_id"`
	Member     string         `json:"member"`
	Mine       bool           `json:"mine"`
	Week       string         `json:"week"` // il lunedì
	Prev       string         `json:"prev"`
	Next       string         `json:"next"`
	Days       []TSDay        `json:"days"`
	Rows       []TSRow        `json:"rows"`
	Total      int            `json:"total"`
	Capacity   int            `json:"capacity"` // minuti attesi nella settimana
	Status     string         `json:"status"`   // draft | submitted | approved | rejected
	Comment    *string        `json:"comment"`
	DecidedBy  *string        `json:"decided_by"`
	SubmitTo   []string       `json:"submit_to"` // chi riceverà la richiesta
	Editable   bool           `json:"editable"`
	CanDecide  bool           `json:"can_decide"`
	Assigned   []TSSuggestion `json:"assigned"`
	Previous   []TSSuggestion `json:"previous"`
	Settings   TimeSettings   `json:"settings"`
	MaxDay     int            `json:"max_day"`
	PrevTotal  int            `json:"prev_total"`
	WeeklyHrs  float64        `json:"weekly_hours"`
	Absences   []Absence      `json:"absences"`
	CanLogHere bool           `json:"can_log"`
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
		return nil, firstErr(err, engine.ErrForbidden)
	}
	st, err := loadTimeSettings(ctx, tx)
	if err != nil {
		return nil, err
	}
	st.CanEdit = canAdminTime(actor)
	out := &Timesheet{MemberID: memberID, Mine: memberID == actor.MemberID, Week: week.Format(time.DateOnly),
		Prev: week.AddDate(0, 0, -7).Format(time.DateOnly), Next: week.AddDate(0, 0, 7).Format(time.DateOnly),
		Days: make([]TSDay, 7), Rows: []TSRow{}, Assigned: []TSSuggestion{}, Previous: []TSSuggestion{}, Settings: st,
		MaxDay: st.MaxDayMinutes, Absences: []Absence{}, SubmitTo: []string{}, Status: "draft", LockContacts: []string{}, Projects: []TSSuggestion{}}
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
	absences, err := absencesOf(ctx, tx, memberID, week, week.AddDate(0, 0, 6))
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

// loadWeekRows riempie le righe della griglia: gli elementi con ore in settimana, con i minuti
// di ogni giorno. Restituisce la posizione di ogni elemento nelle righe.
func loadWeekRows(ctx context.Context, q *timesql.Queries, out *Timesheet, week time.Time) (map[string]int, error) {
	rows, err := q.WeekRows(ctx, timesql.WeekRowsParams{Week: week, MemberID: out.MemberID, EstimateField: FieldEstimate})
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
	plan, err := planItemsOf(ctx, tx, out.MemberID)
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

// CellInput è una cella da impostare: durata scritta a mano ("1h30", "1,5", "0" per svuotare).
type CellInput struct {
	Element  string `json:"element"`
	Date     string `json:"date"`
	Duration string `json:"duration"`
}

// CellsResult: le registrazioni toccate (per il calcolo dei costi) e i totali dei giorni.
type CellsResult struct {
	Logs    []string       `json:"-"`
	Changed int            `json:"changed"`
	Days    map[string]int `json:"days"`
}

// SetCells imposta il totale di una o più celle del timesheet dell'attore, in una transazione.
// Una cella con più registrazioni (ore rapide con note) si aggiusta dalla più recente.
func (s *Service) SetCells(ctx context.Context, tx pgx.Tx, actor engine.Actor, cells []CellInput) (*CellsResult, error) {
	if len(cells) == 0 || len(cells) > 400 {
		return nil, engine.InvalidCode("validation.work.cells_range", "cells", "da 1 a 400 celle per volta")
	}
	st, err := loadTimeSettings(ctx, tx)
	if err != nil {
		return nil, err
	}
	res := &CellsResult{Days: map[string]int{}}
	elCache := map[string]*engine.Element{}
	limit := calendar.Day(time.Now()).AddDate(0, 0, 1)
	dates := map[string]time.Time{}
	for _, c := range cells {
		day, err := s.setOneCell(ctx, tx, actor, st, c, limit, elCache, res)
		if err != nil {
			return nil, err
		}
		dates[day.Format(time.DateOnly)] = day
	}
	// Tetto giornaliero: la somma di tutti gli elementi del giorno.
	for ds := range dates {
		sum, err := timesql.New(tx).DayMinutes(ctx, timesql.DayMinutesParams{MemberID: actor.MemberID, WorkDate: dates[ds]})
		if err != nil {
			return nil, err
		}
		total := int(sum)
		if total > st.MaxDayMinutes {
			return nil, engine.InvalidParams("validation.work.day_over_max", "duration", map[string]any{"date": dates[ds].Format("02/01"), "max": hoursText(st.MaxDayMinutes), "total": hoursText(total)}, "il %s supera il massimo di %s ore al giorno (sono %s)", dates[ds].Format("02/01"), hoursText(st.MaxDayMinutes), hoursText(total))
		}
		res.Days[ds] = total
	}
	if res.Changed > 0 {
		if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "timesheet.update", EntityType: "member", EntityID: actor.MemberID,
			ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, cellsAudit{Cells: res.Changed}); err != nil {
			return nil, err
		}
	}
	return res, nil
}

func hoursText(m int) string {
	if m%60 == 0 {
		return fmt.Sprintf("%d", m/60)
	}
	return strings.Replace(fmt.Sprintf("%.1f", float64(m)/60), ".", ",", 1)
}

// setCell porta la cella (persona, elemento, giorno) a minutes. Restituisce le registrazioni
// scritte o aggiornate (da ricalcolare nei costi).
func (s *Service) setCell(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, day time.Time, minutes int) ([]string, bool, error) {
	ds := day.Format(time.DateOnly)
	q := timesql.New(tx)
	logs, err := q.CellLogs(ctx, timesql.CellLogsParams{MemberID: actor.MemberID, ElementID: el.ID, WorkDate: day})
	if err != nil {
		return nil, false, err
	}
	old := 0
	for _, l := range logs {
		old += int(l.Minutes)
	}
	if old == minutes {
		return nil, false, nil
	}
	touched, err := s.rewriteCell(ctx, q, actor, el, day, logs, old, minutes)
	if err != nil {
		return nil, false, err
	}
	if err := engine.AddActivity(ctx, tx, el.ID, actor.MemberID, "work", "time",
		cellActivity{Minutes: minutes, Date: ds, Timesheet: true}, cellPrevious{Minutes: old}); err != nil {
		return nil, false, err
	}
	return touched, true, nil
}

// rewriteCell scrive le registrazioni della cella: le toglie, ne aggiunge una o accorcia quelle
// più recenti, secondo la differenza fra il valore di prima e il nuovo.
func (s *Service) rewriteCell(ctx context.Context, q *timesql.Queries, actor engine.Actor, el *engine.Element, day time.Time,
	logs []timesql.CellLogsRow, old, minutes int) ([]string, error) {
	var touched []string
	switch {
	case minutes == 0:
		for _, l := range logs {
			if err := q.DeleteWorkLog(ctx, l.ID); err != nil {
				return nil, err
			}
		}
	case minutes > old && len(logs) > 0:
		if err := q.AddLogMinutes(ctx, timesql.AddLogMinutesParams{Delta: int32(minutes - old), ID: logs[0].ID}); err != nil {
			return nil, err
		}
		touched = append(touched, logs[0].ID)
	case minutes > old:
		role, err := q.MemberJobProfile(ctx, actor.MemberID)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
		id := db.NewID()
		if err := q.InsertCellLog(ctx, timesql.InsertCellLogParams{ID: id, ElementID: el.ID, MemberID: actor.MemberID, WorkDate: day,
			Minutes: int32(minutes), RoleKey: role}); err != nil {
			return nil, err
		}
		touched = append(touched, id)
	default: // meno di prima: si toglie dalle registrazioni più recenti
		left := old - minutes
		for _, l := range logs {
			if left <= 0 {
				break
			}
			if int(l.Minutes) <= left {
				if err := q.DeleteWorkLog(ctx, l.ID); err != nil {
					return nil, err
				}
				left -= int(l.Minutes)
				continue
			}
			if err := q.SubLogMinutes(ctx, timesql.SubLogMinutesParams{Delta: int32(left), ID: l.ID}); err != nil {
				return nil, err
			}
			touched = append(touched, l.ID)
			left = 0
		}
	}
	return touched, nil
}

// CopyWeek copia le ore della settimana precedente in quella indicata, solo nelle celle
// vuote e nei giorni scrivibili. Restituisce le registrazioni create e il numero di celle.
func (s *Service) CopyWeek(ctx context.Context, tx pgx.Tx, actor engine.Actor, weekS string) (*CellsResult, int, error) {
	week, err := parseWeek(weekS)
	if err != nil {
		return nil, 0, err
	}
	st, err := loadTimeSettings(ctx, tx)
	if err != nil {
		return nil, 0, err
	}
	q := timesql.New(tx)
	srcs, err := q.PreviousWeekCells(ctx, timesql.PreviousWeekCellsParams{MemberID: actor.MemberID, Week: week})
	if err != nil {
		return nil, 0, err
	}
	var cells []CellInput
	limit := calendar.Day(time.Now()).AddDate(0, 0, 1)
	for _, x := range srcs {
		d := week.AddDate(0, 0, int(x.Day))
		if d.After(limit) || checkOpen(ctx, tx, st, actor.MemberID, d) != nil {
			continue
		}
		has, err := q.CellLogExists(ctx, timesql.CellLogExistsParams{MemberID: actor.MemberID, ElementID: x.ElementID, WorkDate: d})
		if err != nil {
			return nil, 0, err
		}
		if has {
			continue
		}
		gone, err := q.ElementGone(ctx, x.ElementID)
		if err != nil {
			return nil, 0, err
		}
		if gone {
			continue
		}
		cells = append(cells, CellInput{Element: x.ElementID, Date: d.Format(time.DateOnly), Duration: fmt.Sprintf("%dm", x.Minutes)})
	}
	if len(cells) == 0 {
		return &CellsResult{Days: map[string]int{}}, 0, nil
	}
	res, err := s.SetCells(ctx, tx, actor, cells)
	return res, len(cells), err
}

// ---------------------------------------------------------------------------
// Invio e approvazione

// SubmitWeek invia la settimana al responsabile. Senza approvazione richiesta dal tenant
// non c'è nulla da inviare.
func (s *Service) SubmitWeek(ctx context.Context, tx pgx.Tx, actor engine.Actor, weekS string) (*Timesheet, error) {
	week, err := parseWeek(weekS)
	if err != nil {
		return nil, err
	}
	st, err := loadTimeSettings(ctx, tx)
	if err != nil {
		return nil, err
	}
	if !st.RequireApproval {
		return nil, engine.InvalidCode("validation.work.timesheet_no_approval", "week", "in questa organizzazione il timesheet non va approvato")
	}
	q := timesql.New(tx)
	total, err := q.WeekMinutes(ctx, timesql.WeekMinutesParams{MemberID: actor.MemberID, Week: week})
	if err != nil {
		return nil, err
	}
	if total == 0 {
		return nil, engine.InvalidCode("validation.work.week_empty", "week", "la settimana è vuota: non c'è niente da inviare")
	}
	cur, err := q.WeekStatus(ctx, timesql.WeekStatusParams{MemberID: actor.MemberID, Week: week})
	if err == nil && (cur == "submitted" || cur == "approved") {
		return nil, engine.InvalidCode("validation.work.week_already_submitted", "week", "la settimana è già stata inviata")
	}
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	if err := q.SubmitWeekRow(ctx, timesql.SubmitWeekRowParams{MemberID: actor.MemberID, Week: week, Minutes: int32(total)}); err != nil {
		return nil, err
	}
	reqID, err := s.openRequest(ctx, tx, actor.MemberID, week.Format(time.DateOnly), true)
	if err != nil {
		return nil, err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "timesheet.submit", EntityType: "member", EntityID: actor.MemberID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP},
		submitAudit{Week: week.Format(time.DateOnly), Minutes: total, ApprovalRequestID: reqID}); err != nil {
		return nil, err
	}
	return s.GetTimesheet(ctx, tx, actor, week.Format(time.DateOnly), "")
}

// WithdrawWeek richiama una settimana inviata e non ancora decisa.
func (s *Service) WithdrawWeek(ctx context.Context, tx pgx.Tx, actor engine.Actor, weekS string) (*Timesheet, error) {
	week, err := parseWeek(weekS)
	if err != nil {
		return nil, err
	}
	removed, err := timesql.New(tx).WithdrawWeek(ctx, timesql.WithdrawWeekParams{MemberID: actor.MemberID, Week: week})
	if err != nil {
		return nil, err
	}
	if removed == 0 {
		return nil, engine.InvalidCode("validation.work.week_not_pending", "week", "la settimana non è in attesa di approvazione")
	}
	if err := closeRequests(ctx, tx, actor.MemberID, week.Format(time.DateOnly), "cancelled"); err != nil {
		return nil, err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "timesheet.withdraw", EntityType: "member", EntityID: actor.MemberID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, weekAudit{Week: week.Format(time.DateOnly)}); err != nil {
		return nil, err
	}
	return s.GetTimesheet(ctx, tx, actor, week.Format(time.DateOnly), "")
}

// DecideInput: approvare o respingere (con un motivo) la settimana di una persona.
type DecideInput struct {
	Member  string `json:"member"`
	Week    string `json:"week"`
	Approve bool   `json:"approve"`
	Comment string `json:"comment"`
}

// DecideWeek approva o respinge. Chi ha inviato non decide la propria settimana (separazione dei
// compiti). La decisione passa dal motore delle approvazioni, come dall'inbox: stesso passo, stesso
// esito, stesse notifiche.
func (s *Service) DecideWeek(ctx context.Context, tx pgx.Tx, actor engine.Actor, in DecideInput) (*Timesheet, error) {
	week, err := parseWeek(in.Week)
	if err != nil {
		return nil, err
	}
	own := in.Member == actor.MemberID
	if own && !engine.ActsAsAdmin(actor) {
		return nil, engine.InvalidCode("validation.work.own_timesheet", "member", "non puoi decidere il tuo stesso timesheet")
	}
	w := week.Format(time.DateOnly)
	q := timesql.New(tx)
	reqID, stepID, err := s.decidePending(ctx, tx, actor, in.Member, w)
	if err != nil {
		return nil, err
	}
	ok, err := mayDecideWeek(ctx, tx, actor, in.Member, w)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, engine.ErrForbidden
	}
	comment := strings.TrimSpace(in.Comment)
	if !in.Approve && comment == "" {
		return nil, engine.Required("comment", "per respingere indica il motivo")
	}
	// Chi amministra l'organizzazione decide d'ufficio anche la propria settimana, con la motivazione
	// (engine/by_admin.go); la stessa motivazione passa al motore delle approvazioni.
	if own {
		if ctx, err = recordOwnDecision(ctx, tx, actor, in, w, comment); err != nil {
			return nil, err
		}
	}
	status := "approved"
	if !in.Approve {
		status = "rejected"
	}
	if s.ap == nil {
		if err := s.applyDecision(ctx, tx, actor, in.Member, w, status, comment); err != nil {
			return nil, err
		}
		if err := closeRequests(ctx, tx, in.Member, w, status); err != nil {
			return nil, err
		}
		return s.GetTimesheet(ctx, tx, actor, w, in.Member)
	}
	if err := s.decideViaApprovals(ctx, tx, actor, q, in, reqID, stepID, comment); err != nil {
		return nil, err
	}
	return s.GetTimesheet(ctx, tx, actor, w, in.Member)
}

// ReopenWeek riapre una settimana approvata: torna in bozza, la persona corregge e la reinvia (una
// nuova approvazione). La riaprono chi amministra il tempo, chi l'ha approvata e chi decide le
// settimane della persona (mayReopen); il motivo e l'eventuale richiesta di correzione vanno nel
// registro.
func (s *Service) ReopenWeek(ctx context.Context, tx pgx.Tx, actor engine.Actor, member, weekS, reason string) error {
	week, err := parseWeek(weekS)
	if err != nil {
		return err
	}
	w := week.Format(time.DateOnly)
	if ok, err := mayReopen(ctx, tx, actor, member, w); err != nil || !ok {
		return firstErr(err, engine.ErrForbidden)
	}
	asked, err := timesql.New(tx).ReopenWeekRow(ctx, timesql.ReopenWeekRowParams{MemberID: member, Week: w})
	if errors.Is(err, pgx.ErrNoRows) {
		return engine.ErrNotFound
	}
	if err != nil {
		return err
	}
	if err := closeRequests(ctx, tx, member, w, "cancelled"); err != nil {
		return err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "timesheet.reopen", EntityType: "member", EntityID: member,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP},
		reopenAudit{Week: w, Reason: strings.TrimSpace(reason), Request: asked}); err != nil {
		return err
	}
	return notify.TimesheetOutcome(ctx, tx, actor.MemberID, member, "reopened", w, strings.TrimSpace(reason))
}

// PendingWeek è una settimana in attesa della decisione dell'attore.
type PendingWeek struct {
	MemberID    string `json:"member_id"`
	Member      string `json:"member"`
	Week        string `json:"week"`
	Minutes     int    `json:"minutes"`
	SubmittedAt string `json:"submitted_at"`
	Capacity    int    `json:"capacity"`
	// Correction: settimana approvata di cui la persona chiede la correzione (il motivo), da
	// riaprire o lasciare chiusa. Vuoto: settimana inviata da approvare.
	Correction *string `json:"correction,omitempty"`
}

// PendingWeeks elenca le settimane inviate che l'attore può decidere: quelle in cui è tra gli
// approvatori scelti all'invio (direttamente o per delega) o, se amministra il tempo, tutte.
// È lo stesso insieme che il motore mostra in «Le mie approvazioni». Le proprie no, salvo a chi amministra
// l'organizzazione, che le decide d'ufficio (DecideWeek).
func (s *Service) PendingWeeks(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]PendingWeek, error) {
	q := timesql.New(tx)
	rows, err := q.PendingWeeks(ctx, timesql.PendingWeeksParams{MemberID: actor.MemberID, ActsAsAdmin: engine.ActsAsAdmin(actor), TimeAdmin: canAdminTime(actor)})
	if err != nil {
		return nil, err
	}
	out := make([]PendingWeek, len(rows))
	for i, r := range rows {
		out[i] = PendingWeek{MemberID: r.MemberID, Member: r.Member, Week: r.Week, Minutes: int(r.Minutes), SubmittedAt: r.SubmittedAt, Capacity: int(r.Capacity)}
	}
	// Le richieste di correzione delle settimane approvate che l'attore può riaprire.
	crow, err := q.PendingCorrections(ctx)
	if err != nil {
		return nil, err
	}
	asks := make([]PendingWeek, len(crow))
	for i, r := range crow {
		asks[i] = PendingWeek{MemberID: r.MemberID, Member: r.Member, Week: r.Week, Minutes: int(r.Minutes), SubmittedAt: r.SubmittedAt,
			Capacity: int(r.Capacity), Correction: r.Correction}
	}
	for _, p := range asks {
		if ok, err := mayReopen(ctx, tx, actor, p.MemberID, p.Week); err != nil {
			return nil, err
		} else if ok && (p.MemberID != actor.MemberID || engine.ActsAsAdmin(actor)) {
			out = append(out, p)
		}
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
			day.Absence = absenceMinutes(out.Absences, d, int(perDay))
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

// setOneCell controlla e applica una cella (data, durata, permesso sull'elemento) e restituisce il giorno toccato.
func (s *Service) setOneCell(ctx context.Context, tx pgx.Tx, actor engine.Actor, st TimeSettings, c CellInput, limit time.Time, elCache map[string]*engine.Element, res *CellsResult) (time.Time, error) {
	day, err := time.Parse(time.DateOnly, strings.TrimSpace(c.Date))
	if err != nil {
		return time.Time{}, engine.InvalidCode("validation.date_invalid", "date", "data non valida (AAAA-MM-GG)")
	}
	if day.After(limit) {
		return time.Time{}, engine.InvalidCode("validation.work.hours_in_future", "date", "non si registrano ore nel futuro")
	}
	if err := checkOpen(ctx, tx, st, actor.MemberID, day); err != nil {
		return time.Time{}, err
	}
	minutes, err := ParseMinutes(c.Duration)
	if err != nil {
		return time.Time{}, engine.InvalidParams("validation.work.duration_invalid", "duration", map[string]any{"detail": err.Error()}, "%s", err.Error())
	}
	if minutes > 24*60 {
		return time.Time{}, engine.InvalidCode("validation.work.day_24h", "duration", "al massimo 24 ore in un giorno")
	}
	el := elCache[c.Element]
	if el == nil {
		if el, err = s.eng.Get(ctx, tx, actor, c.Element); err != nil {
			return time.Time{}, err
		}
		if ok, err := canLog(ctx, tx, actor, el); err != nil || !ok {
			return time.Time{}, firstErr(err, engine.ErrForbidden)
		}
		elCache[c.Element] = el
	}
	ids, changed, err := s.setCell(ctx, tx, actor, el, day, minutes)
	if err != nil {
		return time.Time{}, err
	}
	res.Logs = append(res.Logs, ids...)
	if changed {
		res.Changed++
	}
	return day, nil
}

// decidePending verifica che la settimana sia inviata e restituisce la richiesta e il passo in attesa (aprendola se manca).
func (s *Service) decidePending(ctx context.Context, tx pgx.Tx, actor engine.Actor, member, w string) (string, string, error) {
	q := timesql.New(tx)
	submitted, err := q.WeekIsSubmitted(ctx, timesql.WeekIsSubmittedParams{MemberID: member, Week: w})
	if err != nil {
		return "", "", err
	}
	if !submitted {
		// Niente da decidere: se l'attore non può nemmeno vedere la persona, vale il divieto.
		if ok, err := canSeeMember(ctx, tx, actor, member); err != nil || !ok {
			return "", "", firstErr(err, engine.ErrForbidden)
		}
		return "", "", engine.InvalidCode("validation.work.week_not_pending", "week", "la settimana non è in attesa di approvazione")
	}
	reqID, stepID, err := pendingStep(ctx, tx, member, w)
	if err != nil {
		return "", "", err
	}
	if reqID == "" {
		// Settimana inviata senza richiesta (non dovrebbe succedere dopo la migrazione 0074): si apre ora.
		if _, err := s.openRequest(ctx, tx, member, w, false); err != nil {
			return "", "", err
		}
		if reqID, stepID, err = pendingStep(ctx, tx, member, w); err != nil {
			return "", "", err
		}
	}
	return reqID, stepID, nil
}

// recordOwnDecision: chi amministra l'organizzazione decide d'ufficio anche la propria settimana, con la motivazione
// (engine/by_admin.go); la stessa motivazione passa al motore delle approvazioni tramite il contesto restituito.
func recordOwnDecision(ctx context.Context, tx pgx.Tx, actor engine.Actor, in DecideInput, w, comment string) (context.Context, error) {
	reason := comment
	if reason == "" {
		reason = engine.ByAdminReasonOf(ctx)
	}
	if err := engine.RecordByAdmin(ctx, tx, actor, engine.ByAdmin{Action: "timesheet.decide_own", InPlaceOf: "chi approva i timesheet",
		Reason: reason, NeedReason: true, Extra: map[string]any{"week": w, "approve": in.Approve}}); err != nil {
		return ctx, err
	}
	return engine.WithByAdminReason(ctx, reason), nil
}

// decideViaApprovals passa la decisione al motore delle approvazioni, aggiungendo chi amministra il tempo tra gli approvatori.
func (s *Service) decideViaApprovals(ctx context.Context, tx pgx.Tx, actor engine.Actor, q *timesql.Queries, in DecideInput, reqID, stepID, comment string) error {
	if canAdminTime(actor) {
		// Gli amministratori del tempo decidono sempre, anche se sono diventati tali dopo l'invio.
		if err := q.AddStepApprover(ctx, timesql.AddStepApproverParams{StepID: stepID, MemberID: actor.MemberID}); err != nil {
			return err
		}
		if err := q.RefreshAssignees(ctx, reqID); err != nil {
			return err
		}
	}
	decision := "approved"
	if !in.Approve {
		decision = "rejected"
	}
	if err := s.ap.Decide(ctx, tx, actor, stepID, approval.DecideInput{Decision: decision, Comment: comment}); err != nil {
		if errors.Is(err, approval.ErrNotPending) {
			return engine.InvalidCode("validation.work.week_not_pending", "week", "la settimana non è in attesa di approvazione")
		}
		return err
	}
	return nil
}
