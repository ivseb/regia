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

import (
	"slices"
)

// Sprint come elementi (architecture.md §12, punto 2): tipo "sprint" nello spazio del team,
// date in start_at/due_at, obiettivo in ext_sprint, appartenenza con la relazione
// "pianificato in". Avvio e chiusura sono passaggi del processo dello sprint: le regole
// sprint_start e sprint_close fotografano l'impegno e spostano gli incompiuti.

// sprintsOf elenca gli sprint dello spazio: pianificati e attivi (e i chiusi con all).
func sprintsOf(ctx context.Context, tx pgx.Tx, spaceID string, all bool) ([]SprintRef, error) {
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
	sp, err := loadSpace(ctx, tx, spaceKey)
	if err != nil {
		return nil, err
	}
	if ok, err := canManageSprints(ctx, tx, actor, sp.ID); err != nil || !ok {
		return nil, firstErr(err, engine.ErrForbidden)
	}
	actor = sprintActor(actor)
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
		title = "Sprint " + itoa(int(n))
	}
	el, err := s.eng.Create(ctx, tx, actor, engine.CreateInput{SpaceKey: sp.Key, TypeKey: TypeSprint, Title: title, DeferStart: true})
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
	if _, err := s.eng.StartProcess(ctx, tx, actor, el); err != nil {
		return nil, err
	}
	return s.eng.Get(ctx, tx, actor, el.ID)
}

func (s *Service) sprint(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*engine.Element, error) {
	el, err := s.eng.Get(ctx, tx, actor, ref)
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
	if ok, err := canManageSprints(ctx, tx, actor, el.SpaceID); err != nil || !ok {
		return nil, firstErr(err, engine.ErrForbidden)
	}
	actor = sprintActor(actor)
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
	return s.eng.Get(ctx, tx, actor, el.ID)
}

// phaseOfCategory restituisce la prima fase del processo dello sprint con la categoria.
func (s *Service) phaseOfCategory(ctx context.Context, tx pgx.Tx, el *engine.Element, cat string) (string, error) {
	states, _, err := s.eng.Phases(ctx, tx, el)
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
	if ok, err := canManageSprints(ctx, tx, actor, el.SpaceID); err != nil || !ok {
		return nil, firstErr(err, engine.ErrForbidden)
	}
	actor = sprintActor(actor)
	to, err := s.phaseOfCategory(ctx, tx, el, "in_progress")
	if err != nil {
		return nil, err
	}
	return s.eng.Transition(ctx, tx, actor, el.ID, to, "", engine.TransitionOpts{})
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
	if ok, err := canManageSprints(ctx, tx, actor, el.SpaceID); err != nil || !ok {
		return nil, firstErr(err, engine.ErrForbidden)
	}
	comment = strings.TrimSpace(comment)
	if comment == "" {
		return nil, engine.Required("comment", "spiega perché riapri lo sprint")
	}
	actor = sprintActor(actor)
	to, err := s.phaseOfCategory(ctx, tx, el, "in_progress")
	if err != nil {
		return nil, err
	}
	return s.eng.Transition(ctx, tx, actor, el.ID, to, comment, engine.TransitionOpts{})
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
	if ok, err := canManageSprints(ctx, tx, actor, el.SpaceID); err != nil || !ok {
		return nil, firstErr(err, engine.ErrForbidden)
	}
	comment = strings.TrimSpace(comment)
	if comment == "" {
		return nil, engine.Required("comment", "spiega perché annulli lo sprint")
	}
	actor = sprintActor(actor)
	states, _, err := s.eng.Phases(ctx, tx, el)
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
	out, err := s.eng.Transition(ctx, tx, actor, el.ID, to, comment, engine.TransitionOpts{})
	if err != nil {
		if active && strings.Contains(err.Error(), "non previsto") {
			return nil, engine.InvalidCode("validation.work.sprint_cancel_active_process", "sprint",
				"il processo dello sprint non prevede di annullare uno sprint attivo: chi amministra i processi applica la proposta dalla scheda dello sprint")
		}
		return nil, err
	}
	relID, err := relationTypeID(ctx, tx, RelPlannedIn)
	if err != nil {
		return nil, err
	}
	open, err := boardsql.New(tx).OpenSprintItems(ctx, boardsql.OpenSprintItemsParams{SprintID: el.ID, TypeID: relID})
	if err != nil {
		return nil, err
	}
	for _, id := range open {
		item, err := s.eng.Get(ctx, tx, actor, id)
		if err != nil {
			return nil, err
		}
		if err := s.planIn(ctx, tx, actor, item, ""); err != nil {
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
	if ok, err := canManageSprints(ctx, tx, actor, el.SpaceID); err != nil || !ok {
		return nil, firstErr(err, engine.ErrForbidden)
	}
	actor = sprintActor(actor)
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
	return s.eng.Transition(ctx, tx, actor, el.ID, to, "", engine.TransitionOpts{})
}

// carryOver sposta gli elementi non chiusi dello sprint e li ricorda per il burndown.
func (s *Service) carryOver(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, moveTo string) (string, error) {
	relID, err := relationTypeID(ctx, tx, RelPlannedIn)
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
		item, err := s.eng.Get(ctx, tx, engine.Actor{MemberID: actor.MemberID, Permissions: []string{"element.read"}}, id)
		if err != nil {
			return "", err
		}
		if err := s.planIn(ctx, tx, actor, item, target); err != nil {
			return "", err
		}
	}
	if err := q.RememberCarriedOver(ctx, boardsql.RememberCarriedOverParams{ElementID: el.ID, CarriedOver: open}); err != nil {
		return "", err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "sprint.carry_over", EntityType: TypeSprint, EntityID: el.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, carryOverDTO{Items: len(open), To: label}); err != nil {
		return "", err
	}
	return itoa(len(open)) + " incompiuti spostati in " + label, nil
}

// actionSprintStart fotografa l'impegno: punti degli elementi pianificati (o il loro
// numero, se nessuno ha punti). Uno sprint chiuso per errore e riaperto («Riapri lo sprint») tiene
// l'impegno dell'avvio, così il burndown non cambia: si toglie solo l'ora di chiusura.
func (s *Service) actionSprintStart(ctx context.Context, tx pgx.Tx, _ engine.Actor, el *engine.Element, _ engine.Action) (string, error) {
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
	return "impegno: " + itoa(items) + " elementi (senza punti)", nil
}

// actionSprintClose sposta gli incompiuti (se non l'ha già fatto la chiusura con la scelta
// della destinazione) e registra l'ora di chiusura.
func (s *Service) actionSprintClose(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, a engine.Action) (string, error) {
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

// ---------------------------------------------------------------------------
// Backlog

// BacklogItem è un elemento del backlog o di uno sprint.
type BacklogItem struct {
	ID       string       `json:"id"`
	Key      string       `json:"key"`
	Title    string       `json:"title"`
	Type     string       `json:"type"`
	State    string       `json:"state"`
	Category string       `json:"category"`
	Assignee string       `json:"assignee,omitempty"`
	Priority string       `json:"priority,omitempty"`
	Points   *float64     `json:"points,omitempty"`
	Epic     string       `json:"epic,omitempty"`
	Sprint   string       `json:"sprint,omitempty"` // id dello sprint ("" = backlog)
	Tags     []engine.Tag `json:"tags,omitempty"`   // etichette
}

// SprintView è uno sprint con i suoi elementi e i totali.
type SprintView struct {
	SprintRef
	Goal      string  `json:"goal"`
	Points    float64 `json:"points"`
	Done      float64 `json:"points_done"`
	Items     int     `json:"items"`
	DoneItems int     `json:"items_done"`
}

// Backlog è la pagina "Backlog e sprint" di uno spazio.
type Backlog struct {
	Space      Ref               `json:"space"`
	Sprints    []SprintView      `json:"sprints"`
	Items      []BacklogItem     `json:"items"` // tutti: quelli con Sprint = "" sono il backlog
	Members    map[string]string `json:"members"`
	Epics      map[string]Ref    `json:"epics"`
	Priorities []Option          `json:"priorities"`
	CanManage  bool              `json:"can_manage"`
	CanWork    bool              `json:"can_work"`
	// CanRank: l'attore ordina il backlog (anche senza poter pianificare o modificare).
	CanRank   bool `json:"can_rank"`
	Truncated bool `json:"truncated"`
	// Closed: gli ultimi sprint chiusi, da riaprire (solo per chi gestisce gli sprint).
	Closed []SprintView `json:"closed"`
	// Lead: l'attore guida il team o lo spazio (gestisce gli sprint anche in sola lettura).
	Lead bool `json:"lead"`
	// AccessFrom: chi concede il permesso di modifica (amministratori), per il riquadro di sola lettura.
	AccessFrom []string `json:"access_from"`
	// CreateTypes: i tipi che «Nuovo elemento» propone (quelli della board dello spazio).
	CreateTypes []CreateType `json:"create_types"`
	// Solo con la paginazione (BacklogPage.Limit > 0): totale del backlog senza sprint (calcolato
	// con Offset = 0) e se dopo la pagina ce ne sono altri. Gli elementi degli sprint sono sempre tutti.
	BacklogTotal int  `json:"backlog_total,omitempty"`
	More         bool `json:"more,omitempty"`
	// EmptyEpics: gli epic aperti dello spazio senza story (per esempio quello appena nato da un work
	// package accettato): gli epic non stanno negli sprint, e senza questa lista non si vedevano.
	EmptyEpics []Ref `json:"empty_epics"`
}

// BacklogPage chiede una pagina del solo backlog (gli elementi senza sprint); Limit = 0 è la
// risposta completa di sempre (fino a BoardLimit voci).
type BacklogPage struct{ Limit, Offset int }

// BacklogMaxPage è il massimo di voci del backlog per pagina.
const BacklogMaxPage = 2000

// GetBacklog restituisce sprint aperti e backlog (elementi non chiusi), nell'ordine manuale.
func (s *Service) GetBacklog(ctx context.Context, tx pgx.Tx, actor engine.Actor, spaceKey, q string) (*Backlog, error) {
	return s.GetBacklogPage(ctx, tx, actor, spaceKey, q, BacklogPage{})
}

// GetBacklogPage è GetBacklog con la paginazione del backlog.
func (s *Service) GetBacklogPage(ctx context.Context, tx pgx.Tx, actor engine.Actor, spaceKey, q string, page BacklogPage) (*Backlog, error) {
	if !actor.HasSomewhere("element.read") {
		return nil, engine.ErrForbidden
	}
	sp, err := loadSpace(ctx, tx, spaceKey)
	if err != nil {
		return nil, err
	}
	out := &Backlog{Space: Ref{Key: sp.Key, Title: sp.Name}, Items: []BacklogItem{}, Members: map[string]string{},
		Epics: map[string]Ref{}, Priorities: []Option{}, Sprints: []SprintView{}}
	if err := backlogAccess(ctx, tx, actor, sp.ID, out); err != nil {
		return nil, err
	}
	sprintIDs, err := backlogSprints(ctx, tx, sp.ID, out)
	if err != nil {
		return nil, err
	}
	itemKeys, err := workItemTypes(ctx, tx, false)
	if err != nil {
		return nil, err
	}
	bst, err := s.Settings(ctx, tx, sp.ID)
	if err != nil {
		return nil, err
	}
	if out.CreateTypes, err = createTypesOf(ctx, tx, bst.Types); err != nil {
		return nil, err
	}
	tids, err := typeIDs(ctx, tx, itemKeys)
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(tids))
	for _, id := range tids {
		ids = append(ids, id)
	}
	// Backlog: elementi aperti; negli sprint anche quelli chiusi (per i totali e la lista).
	// Con la paginazione due letture: tutti gli elementi degli sprint e una pagina del resto.
	args := []any{sp.ID, ids, sprintIDs}
	base := `e.space_id = $1 and e.type_id = any($2::uuid[]) and e.deleted_at is null and not e.is_draft`
	if strings.TrimSpace(q) != "" {
		pred, a, err := s.eng.QueryPredicate(ctx, tx, actor, q, args)
		if err != nil {
			return nil, err
		}
		base += " and " + pred
		args = a
	}
	rd := &backlogReader{tx: tx, out: out, sprintIDs: sprintIDs, members: map[string]bool{}, epics: map[string]bool{}}
	if err := rd.readPage(ctx, page, args, base); err != nil {
		return nil, err
	}
	backlogSprintTotals(out)
	if err := s.backlogFinish(ctx, tx, actor, sp.ID, out, rd); err != nil {
		return nil, err
	}
	return out, nil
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

// backlogAccess compila in out i permessi di chi guarda e gli ultimi sprint chiusi.
func backlogAccess(ctx context.Context, tx pgx.Tx, actor engine.Actor, spaceID string, out *Backlog) error {
	var err error
	if out.CanManage, err = canManageSprints(ctx, tx, actor, spaceID); err != nil {
		return err
	}
	if out.CanWork, err = canWork(ctx, tx, actor, spaceID); err != nil {
		return err
	}
	if out.CanRank, err = canRank(ctx, tx, actor, spaceID); err != nil {
		return err
	}
	out.Closed, out.AccessFrom = []SprintView{}, []string{}
	if out.Lead, err = leadsSpace(ctx, tx, actor, spaceID); err != nil {
		return err
	}
	if !out.CanWork {
		if out.AccessFrom, err = grantersOf(ctx, tx, actor); err != nil {
			return err
		}
	}
	if out.CanManage {
		all, err := sprintsOf(ctx, tx, spaceID, true)
		if err != nil {
			return err
		}
		for _, x := range all {
			if x.Category == "done" && len(out.Closed) < 3 {
				out.Closed = append(out.Closed, SprintView{SprintRef: x})
			}
		}
	}
	return nil
}

// backlogSprints carica gli sprint aperti in out e ne restituisce gli id.
func backlogSprints(ctx context.Context, tx pgx.Tx, spaceID string, out *Backlog) ([]string, error) {
	sprints, err := sprintsOf(ctx, tx, spaceID, false)
	if err != nil {
		return nil, err
	}
	sprintIDs := []string{}
	for _, x := range sprints {
		v := SprintView{SprintRef: x}
		v.Goal, _ = boardsql.New(tx).SprintGoal(ctx, x.ID)
		out.Sprints = append(out.Sprints, v)
		sprintIDs = append(sprintIDs, x.ID)
	}
	return sprintIDs, nil
}

const backlogPlanned = `select r.source_id as id from relations r join relation_types rt on rt.tenant_id = r.tenant_id and rt.id = r.type_id and rt.key = 'planned_in'
	      where r.target_id = any($3)`

const backlogOpenIDs = `select x.id from elements x where x.space_id = $1 and x.type_id = any($2::uuid[]) and x.deleted_at is null and (x.confidential_root_id is null or conf_viewer_ok(x.confidential_root_id)) and not x.is_draft and x.resolved_at is null`

const backlogLateral = `left join lateral (select r.target_id from relations r join relation_types rt on rt.tenant_id = r.tenant_id and rt.id = r.type_id
	                   and rt.key = 'planned_in' where r.source_id = e.id limit 1) pl on true`

// backlogReader raccoglie le voci lette dal backlog e gli id di persone ed epic da etichettare.
type backlogReader struct {
	tx        pgx.Tx
	out       *Backlog
	sprintIDs []string
	members   map[string]bool
	epics     map[string]bool
}

// read esegue la query delle voci. SQL testuale: il filtro dell'utente (linguaggio di ricerca) è un predicato con parametri
// posizionali già numerati dal motore, e le tre letture (con e senza pagina) condividono la stessa query con frammenti diversi.
func (b *backlogReader) read(ctx context.Context, idsSQL, where, tail string, args []any) error {
	rows, err := b.tx.Query(ctx, `
	select e.id::text, e.ref, e.title, t.key, coalesce(o.name, ''), coalesce(o.category, ''),
	       coalesce(e.assignee_id::text, ''), coalesce(e.fields->>'`+FieldPriority+`', ''),
	       case when jsonb_typeof(e.fields->'`+FieldPoints+`') = 'number' then (e.fields->>'`+FieldPoints+`')::float8 end,
	       coalesce(case when pt.key = 'epic' then p.id::text end, case when gt.key = 'epic' then gp.id::text end, ''),
	       coalesce(pl.target_id::text, '')
	from (`+idsSQL+`) ids
	join elements e on (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and e.id = ids.id
	join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
	join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id
	left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
	left join elements p on (p.confidential_root_id is null or conf_viewer_ok(p.confidential_root_id)) and p.tenant_id = e.tenant_id and p.id = e.parent_id
	left join element_types pt on pt.tenant_id = p.tenant_id and pt.id = p.type_id
	left join elements gp on (gp.confidential_root_id is null or conf_viewer_ok(gp.confidential_root_id)) and gp.tenant_id = p.tenant_id and gp.id = p.parent_id
	left join element_types gt on gt.tenant_id = gp.tenant_id and gt.id = gp.type_id
	`+backlogLateral+`
	where `+where+`
	order by e.rank collate "C" nulls last, e.number `+tail, args...)
	if err != nil {
		return err
	}
	var it BacklogItem
	_, err = pgx.ForEachRow(rows, []any{&it.ID, &it.Key, &it.Title, &it.Type, &it.State, &it.Category, &it.Assignee, &it.Priority, &it.Points, &it.Epic, &it.Sprint},
		func() error {
			// Un elemento pianificato in uno sprint chiuso (dati vecchi) torna nel backlog.
			if it.Sprint != "" && !slices.Contains(b.sprintIDs, it.Sprint) {
				it.Sprint = ""
			}
			if it.Assignee != "" {
				b.members[it.Assignee] = true
			}
			if it.Epic != "" {
				b.epics[it.Epic] = true
			}
			b.out.Items = append(b.out.Items, it)
			it = BacklogItem{}
			return nil
		})
	return err
}

// readPage legge le voci del backlog: tutte con un tetto, oppure gli sprint e una pagina del resto.
func (rd *backlogReader) readPage(ctx context.Context, page BacklogPage, args []any, base string) error {
	var err error
	if page.Limit <= 0 {
		a := append(append([]any{}, args...), BoardLimit+1)
		err = rd.read(ctx, backlogOpenIDs+` union `+backlogPlanned, base+` and (e.resolved_at is null or pl.target_id = any($3::uuid[]))`, `limit $`+itoa(len(a)), a)
		if err != nil {
			return err
		}
		if len(rd.out.Items) > BoardLimit {
			rd.out.Items, rd.out.Truncated = rd.out.Items[:BoardLimit], true
		}
	} else {
		page.Limit = min(page.Limit, BacklogMaxPage)
		a := append(append([]any{}, args...), BoardLimit)
		if err = rd.read(ctx, backlogPlanned, base+` and pl.target_id = any($3::uuid[])`, `limit $`+itoa(len(a)), a); err != nil {
			return err
		}
		nSprint := len(rd.out.Items)
		backlogWhere := base + ` and e.resolved_at is null and (pl.target_id is null or pl.target_id <> all($3::uuid[]))`
		a = append(append([]any{}, args...), page.Limit+1, max(page.Offset, 0))
		if err = rd.read(ctx, backlogOpenIDs, backlogWhere, `limit $`+itoa(len(a)-1)+` offset $`+itoa(len(a)), a); err != nil {
			return err
		}
		if len(rd.out.Items)-nSprint > page.Limit {
			rd.out.Items, rd.out.More = rd.out.Items[:nSprint+page.Limit], true
		}
		if page.Offset <= 0 && !rd.out.More {
			rd.out.BacklogTotal = len(rd.out.Items) - nSprint // tutto il backlog è nella pagina: niente conteggio
		} else if page.Offset <= 0 {
			err = rd.tx.QueryRow(ctx, `select count(*) from (`+backlogOpenIDs+`) ids join elements e on (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and e.id = ids.id `+backlogLateral+` where `+backlogWhere, args...).Scan(&rd.out.BacklogTotal)
			if err != nil {
				return err
			}
		}
	}
	return nil
}

// backlogSprintTotals somma voci e punti di ogni sprint.
func backlogSprintTotals(out *Backlog) {
	for i := range out.Sprints {
		v := &out.Sprints[i]
		for _, it := range out.Items {
			if it.Sprint != v.ID {
				continue
			}
			v.Items++
			p := 0.0
			if it.Points != nil {
				p = *it.Points
			}
			v.Points += p
			if it.Category == "done" {
				v.DoneItems++
				v.Done += p
			}
		}
	}
}

// backlogFinish aggiunge etichette, priorità ed epic vuote alle voci lette.
func (s *Service) backlogFinish(ctx context.Context, tx pgx.Tx, actor engine.Actor, spaceID string, out *Backlog, rd *backlogReader) error {
	ids2 := make([]string, len(out.Items))
	for i, it := range out.Items {
		ids2[i] = it.ID
	}
	tags, err := engine.TagsOf(ctx, tx, actor.MemberID, ids2)
	if err != nil {
		return err
	}
	for i := range out.Items {
		out.Items[i].Tags = tags[out.Items[i].ID]
	}
	b := &Board{Members: out.Members, Epics: out.Epics, Priorities: out.Priorities, Settings: &BoardSettings{Swimlane: "none"}}
	if err := s.boardLabels(ctx, tx, spaceID, b, rd.members, rd.epics); err != nil {
		return err
	}
	out.Priorities = b.Priorities
	empty, err := boardsql.New(tx).EmptyEpics(ctx, spaceID)
	if err != nil {
		return err
	}
	out.EmptyEpics = make([]Ref, len(empty))
	for i, e := range empty {
		out.EmptyEpics[i] = Ref(e)
	}
	return nil
}
