package work

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/work/internal/boardsql"
	"regia/internal/platform/audit"
	"regia/internal/platform/sqlval"
)

// Sprint come elementi (architecture.md §12, punto 2): tipo "sprint" nello spazio del team,
// date in start_at/due_at, obiettivo in ext_sprint, appartenenza con la relazione
// "pianificato in". Avvio e chiusura sono passaggi del processo dello sprint: le regole
// sprint_start e sprint_close fotografano l'impegno e spostano gli incompiuti.

// SprintsOf elenca gli sprint dello spazio: pianificati e attivi (e i chiusi con all).
func SprintsOf(ctx context.Context, tx pgx.Tx, spaceID string, all bool) ([]SprintRef, error) {
	rows, err := boardsql.New(tx).SprintsOf(ctx, boardsql.SprintsOfParams{SpaceID: spaceID, AllSprints: all})
	if err != nil {
		return nil, err
	}
	out := make([]SprintRef, len(rows))
	for i, r := range rows {
		out[i] = SprintRef(r)
	}
	return out, nil
}

// SprintInput crea o modifica uno sprint.
type SprintInput struct {
	Title *string `json:"title"`
	Goal  *string `json:"goal"`
	Start *string `json:"start"` // AAAA-MM-GG
	End   *string `json:"end"`
}

func parseDay(field string, v *string) (*time.Time, error) {
	if v == nil || strings.TrimSpace(*v) == "" {
		return nil, nil
	}
	d, err := time.Parse(time.DateOnly, strings.TrimSpace(*v))
	if err != nil {
		return nil, engine.InvalidCode("validation.date_invalid", field, "data non valida (AAAA-MM-GG)")
	}
	return &d, nil
}

// CreateSprint crea uno sprint nello spazio (pianificato).
func (s *Service) CreateSprint(ctx context.Context, tx pgx.Tx, actor engine.Actor, spaceKey string, in SprintInput) (*engine.Element, error) {
	sp, err := LoadSpace(ctx, tx, spaceKey)
	if err != nil {
		return nil, err
	}
	if ok, err := CanManageSprints(ctx, tx, actor, sp.ID); err != nil || !ok {
		return nil, FirstErr(err, engine.ErrForbidden)
	}
	actor = SprintActor(actor)
	start, err := parseDay("start", in.Start)
	if err != nil {
		return nil, err
	}
	end, err := parseDay("end", in.End)
	if err != nil {
		return nil, err
	}
	if start != nil && end != nil && end.Before(*start) {
		return nil, engine.InvalidCode("validation.work.sprint_end_before_start", "end", "la fine viene prima dell'inizio")
	}
	title := ""
	if in.Title != nil {
		title = strings.TrimSpace(*in.Title)
	}
	if title == "" {
		n, err := boardsql.New(tx).NextSprintNumber(ctx, sp.ID)
		if err != nil {
			return nil, err
		}
		title = "Sprint " + Itoa(int(n))
	}
	el, err := s.Eng.Create(ctx, tx, actor, engine.CreateInput{SpaceKey: sp.Key, TypeKey: TypeSprint, Title: title, DeferStart: true})
	if err != nil {
		return nil, err
	}
	goal := ""
	if in.Goal != nil {
		goal = strings.TrimSpace(*in.Goal)
	}
	q := boardsql.New(tx)
	if err := q.InsertSprintGoal(ctx, boardsql.InsertSprintGoalParams{ElementID: el.ID, Goal: goal}); err != nil {
		return nil, err
	}
	if err := q.SetSprintDates(ctx, boardsql.SetSprintDatesParams{ID: el.ID, StartAt: start, DueAt: end}); err != nil {
		return nil, err
	}
	el.StartAt, el.DueAt = start, end
	if _, err := s.Eng.StartProcess(ctx, tx, actor, el); err != nil {
		return nil, err
	}
	return s.Eng.Get(ctx, tx, actor, el.ID)
}

func (s *Service) sprint(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*engine.Element, error) {
	el, err := s.Eng.Get(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	if el.TypeKey != TypeSprint {
		return nil, engine.ErrNotFound
	}
	return el, nil
}

// UpdateSprint modifica titolo, obiettivo e date.
func (s *Service) UpdateSprint(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, in SprintInput) (*engine.Element, error) {
	el, err := s.sprint(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	if ok, err := CanManageSprints(ctx, tx, actor, el.SpaceID); err != nil || !ok {
		return nil, FirstErr(err, engine.ErrForbidden)
	}
	actor = SprintActor(actor)
	if in.Title != nil {
		t := strings.TrimSpace(*in.Title)
		if t == "" || len(t) > 200 {
			return nil, engine.TooLong("title", 200, "titolo obbligatorio, massimo 200 caratteri")
		}
		if err := boardsql.New(tx).SetTitle(ctx, boardsql.SetTitleParams{ID: el.ID, Title: t, UpdatedBy: sqlval.OptionalString(actor.MemberID)}); err != nil {
			return nil, err
		}
	}
	if in.Goal != nil {
		if err := boardsql.New(tx).UpsertSprintGoal(ctx, boardsql.UpsertSprintGoalParams{ElementID: el.ID, Goal: strings.TrimSpace(*in.Goal)}); err != nil {
			return nil, err
		}
	}
	if in.Start != nil || in.End != nil {
		if err := updateSprintDates(ctx, tx, el, in); err != nil {
			return nil, err
		}
	}
	if err := engine.AddActivity(ctx, tx, el.ID, actor.MemberID, "work", "sprint.update", in, nil); err != nil {
		return nil, err
	}
	return s.Eng.Get(ctx, tx, actor, el.ID)
}

// updateSprintDates cambia inizio e fine dello sprint, controllando che la fine non preceda l'inizio.
func updateSprintDates(ctx context.Context, tx pgx.Tx, el *engine.Element, in SprintInput) error {
	var err error
	start, end := el.StartAt, el.DueAt
	if in.Start != nil {
		if start, err = parseDay("start", in.Start); err != nil {
			return err
		}
	}
	if in.End != nil {
		if end, err = parseDay("end", in.End); err != nil {
			return err
		}
	}
	if start != nil && end != nil && end.Before(*start) {
		return engine.InvalidCode("validation.work.sprint_end_before_start", "end", "la fine viene prima dell'inizio")
	}
	if err := boardsql.New(tx).UpdateSprintDates(ctx, boardsql.UpdateSprintDatesParams{ID: el.ID, StartAt: start, DueAt: end}); err != nil {
		return err
	}
	return nil
}

// phaseOfCategory restituisce la prima fase del processo dello sprint con la categoria.
func (s *Service) phaseOfCategory(ctx context.Context, tx pgx.Tx, el *engine.Element, cat string) (string, error) {
	states, _, err := s.Eng.Phases(ctx, tx, el)
	if err != nil {
		return "", err
	}
	for _, st := range states {
		if st.Category == cat && !st.OffPath {
			return st.Name, nil
		}
	}
	return "", engine.InvalidParams("validation.work.sprint_no_phase", "sprint", map[string]any{"category": cat}, "il processo dello sprint non ha una fase %s", cat)
}

// StartSprint porta lo sprint nella fase attiva (gate: date e un solo sprint attivo).
func (s *Service) StartSprint(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*engine.Element, error) {
	el, err := s.sprint(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	if ok, err := CanManageSprints(ctx, tx, actor, el.SpaceID); err != nil || !ok {
		return nil, FirstErr(err, engine.ErrForbidden)
	}
	actor = SprintActor(actor)
	to, err := s.phaseOfCategory(ctx, tx, el, "in_progress")
	if err != nil {
		return nil, err
	}
	return s.Eng.Transition(ctx, tx, actor, el.ID, to, "", engine.TransitionOpts{})
}

// ReopenSprint riporta attivo uno sprint chiuso, con il motivo (il processo lo chiede; gate: un
// solo sprint attivo). L'impegno fotografato all'avvio resta quello.
func (s *Service) ReopenSprint(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref, comment string) (*engine.Element, error) {
	el, err := s.sprint(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	if el.StateCategory != "done" {
		return nil, engine.InvalidCode("validation.work.sprint_reopen_closed", "sprint", "si riapre solo uno sprint chiuso")
	}
	if ok, err := CanManageSprints(ctx, tx, actor, el.SpaceID); err != nil || !ok {
		return nil, FirstErr(err, engine.ErrForbidden)
	}
	comment = strings.TrimSpace(comment)
	if comment == "" {
		return nil, engine.Required("comment", "spiega perché riapri lo sprint")
	}
	actor = SprintActor(actor)
	to, err := s.phaseOfCategory(ctx, tx, el, "in_progress")
	if err != nil {
		return nil, err
	}
	return s.Eng.Transition(ctx, tx, actor, el.ID, to, comment, engine.TransitionOpts{})
}

// CancelSprint annulla uno sprint pianificato o attivo (avviato per errore), con il motivo. Gli
// elementi non chiusi tornano nel backlog: uno sprint annullato non ne tiene. Un processo dello
// sprint che non prevede l'annullamento di uno sprint attivo (organizzazioni create prima) lo dice: chi amministra i processi applica la proposta dalla scheda dello sprint.
func (s *Service) CancelSprint(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref, comment string) (*engine.Element, error) {
	el, err := s.sprint(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	if el.StateCategory != "todo" && el.StateCategory != "in_progress" {
		return nil, engine.InvalidCode("validation.work.sprint_cancel_open", "sprint", "si annulla solo uno sprint pianificato o attivo")
	}
	if ok, err := CanManageSprints(ctx, tx, actor, el.SpaceID); err != nil || !ok {
		return nil, FirstErr(err, engine.ErrForbidden)
	}
	comment = strings.TrimSpace(comment)
	if comment == "" {
		return nil, engine.Required("comment", "spiega perché annulli lo sprint")
	}
	actor = SprintActor(actor)
	states, _, err := s.Eng.Phases(ctx, tx, el)
	if err != nil {
		return nil, err
	}
	to := ""
	for _, st := range states {
		if st.Category == "cancelled" {
			to = st.Name
			break
		}
	}
	if to == "" {
		return nil, engine.InvalidParams("validation.work.sprint_no_phase", "sprint", map[string]any{"category": "cancelled"}, "il processo dello sprint non ha una fase cancelled")
	}
	active := el.StateCategory == "in_progress"
	out, err := s.Eng.Transition(ctx, tx, actor, el.ID, to, comment, engine.TransitionOpts{})
	if err != nil {
		if active && strings.Contains(err.Error(), "non previsto") {
			return nil, engine.InvalidCode("validation.work.sprint_cancel_active_process", "sprint",
				"il processo dello sprint non prevede di annullare uno sprint attivo: chi amministra i processi applica la proposta dalla scheda dello sprint")
		}
		return nil, err
	}
	relID, err := RelationTypeID(ctx, tx, RelPlannedIn)
	if err != nil {
		return nil, err
	}
	open, err := boardsql.New(tx).OpenSprintItems(ctx, boardsql.OpenSprintItemsParams{SprintID: el.ID, TypeID: relID})
	if err != nil {
		return nil, err
	}
	for _, id := range open {
		item, err := s.Eng.Get(ctx, tx, actor, id)
		if err != nil {
			return nil, err
		}
		if err := s.PlanIn(ctx, tx, actor, item, ""); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// CloseSprint sposta gli incompiuti (next = primo sprint pianificato, backlog, oppure la
// chiave di uno sprint) e chiude lo sprint.
func (s *Service) CloseSprint(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref, moveTo string) (*engine.Element, error) {
	el, err := s.sprint(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	if el.StateCategory != "in_progress" {
		return nil, engine.InvalidCode("validation.work.sprint_close_active", "sprint", "si chiude solo uno sprint attivo")
	}
	if ok, err := CanManageSprints(ctx, tx, actor, el.SpaceID); err != nil || !ok {
		return nil, FirstErr(err, engine.ErrForbidden)
	}
	actor = SprintActor(actor)
	to, err := s.phaseOfCategory(ctx, tx, el, "done")
	if err != nil {
		return nil, err
	}
	if moveTo == "" {
		moveTo = "next"
	}
	if _, err := s.carryOver(ctx, tx, actor, el, moveTo); err != nil {
		return nil, err
	}
	return s.Eng.Transition(ctx, tx, actor, el.ID, to, "", engine.TransitionOpts{})
}

// carryOver sposta gli elementi non chiusi dello sprint e li ricorda per il burndown.
func (s *Service) carryOver(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, moveTo string) (string, error) {
	relID, err := RelationTypeID(ctx, tx, RelPlannedIn)
	if err != nil {
		return "", err
	}
	q := boardsql.New(tx)
	open, err := q.CarryOverItems(ctx, boardsql.CarryOverItemsParams{SprintID: el.ID, TypeID: relID})
	if err != nil || len(open) == 0 {
		return "", err
	}
	target, label := "", "backlog"
	switch strings.ToLower(moveTo) {
	case "backlog":
	case "next":
		next, err := q.NextPlannedSprint(ctx, boardsql.NextPlannedSprintParams{SpaceID: el.SpaceID, SprintID: el.ID})
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return "", err
		}
		if err == nil {
			target, label = next.ID, next.Key
		}
	default:
		nx, err := s.sprint(ctx, tx, actor, moveTo)
		if err != nil {
			return "", engine.NotFound("move_to", "sprint", "sprint di destinazione inesistente")
		}
		if nx.SpaceID != el.SpaceID || nx.ID == el.ID || nx.StateCategory == "done" || nx.StateCategory == "cancelled" {
			return "", engine.InvalidCode("validation.work.sprint_move_target", "move_to", "la destinazione è uno sprint aperto dello stesso spazio, diverso da questo")
		}
		target, label = nx.ID, nx.Key
	}
	for _, id := range open {
		item, err := s.Eng.Get(ctx, tx, engine.Actor{MemberID: actor.MemberID, Permissions: []string{"element.read"}}, id)
		if err != nil {
			return "", err
		}
		if err := s.PlanIn(ctx, tx, actor, item, target); err != nil {
			return "", err
		}
	}
	if err := q.RememberCarriedOver(ctx, boardsql.RememberCarriedOverParams{ElementID: el.ID, CarriedOver: open}); err != nil {
		return "", err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "sprint.carry_over", EntityType: TypeSprint, EntityID: el.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, CarryOverDTO{Items: len(open), To: label}); err != nil {
		return "", err
	}
	return Itoa(len(open)) + " incompiuti spostati in " + label, nil
}

// ActionSprintStart fotografa l'impegno: punti degli elementi pianificati (o il loro
// numero, se nessuno ha punti). Uno sprint chiuso per errore e riaperto («Riapri lo sprint») tiene
// l'impegno dell'avvio, così il burndown non cambia: si toglie solo l'ora di chiusura.
func (s *Service) ActionSprintStart(ctx context.Context, tx pgx.Tx, _ engine.Actor, el *engine.Element, _ engine.Action) (string, error) {
	if el.TypeKey != TypeSprint {
		return "azione sprint_start valida solo sugli sprint", nil
	}
	q := boardsql.New(tx)
	reopened, err := q.ReopenSprintClock(ctx, el.ID)
	if err != nil {
		return "", err
	}
	if reopened > 0 {
		return "sprint riaperto: resta l'impegno dell'avvio", nil
	}
	load, err := q.SprintCommitment(ctx, el.ID)
	if err != nil {
		return "", err
	}
	items := int(load.Items)
	unit, committed := "points", load.Points
	if load.Points == 0 {
		unit, committed = "items", float64(items)
	}
	if err := q.StartSprintClock(ctx, boardsql.StartSprintClockParams{ElementID: el.ID, Committed: &committed, CommittedUnit: unit}); err != nil {
		return "", err
	}
	if unit == "points" {
		return "impegno: " + fmtNum(committed) + " punti", nil
	}
	return "impegno: " + Itoa(items) + " elementi (senza punti)", nil
}

// ActionSprintClose sposta gli incompiuti (se non l'ha già fatto la chiusura con la scelta
// della destinazione) e registra l'ora di chiusura.
func (s *Service) ActionSprintClose(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, a engine.Action) (string, error) {
	if el.TypeKey != TypeSprint {
		return "azione sprint_close valida solo sugli sprint", nil
	}
	if err := boardsql.New(tx).StopSprintClock(ctx, el.ID); err != nil {
		return "", err
	}
	note, err := s.carryOver(ctx, tx, actor, el, a.Ref)
	if err != nil {
		return "", err
	}
	if note == "" {
		return "", engine.ErrNoEffect
	}
	return note, nil
}

func fmtNum(f float64) string {
	return strings.Replace(strconv.FormatFloat(f, 'f', -1, 64), ".", ",", 1)
}
