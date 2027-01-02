package board

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/work/core"
	"regia/internal/modules/work/epic"
	"regia/internal/modules/work/internal/boardsql"
	"regia/internal/platform/audit"
	"regia/internal/platform/db"
)

// Board del team: colonne = fasi del processo (più fasi per colonna se serve), limite WIP
// per colonna, swimlane per assegnatario, epic o priorità, card nell'ordine manuale.
// La configurazione è una vista (tabella views, kind "board") dello spazio.

// BoardColumn è una colonna: nome, fasi che raccoglie, limite WIP (0 = nessuno).
type BoardColumn struct {
	Name   string   `json:"name"`
	Phases []string `json:"phases"`
	WIP    int      `json:"wip"`
	Color  string   `json:"color,omitempty"`
	// TypePhases: per un tipo di elemento le fasi della colonna sono queste e non Phases (processi
	// diversi per tipo). Un tipo senza voce usa Phases.
	TypePhases map[string][]string `json:"type_phases,omitempty"`
}

// phasesFor sono le fasi della colonna per un tipo di elemento.
func (c BoardColumn) phasesFor(typ string) []string {
	if p := c.TypePhases[typ]; len(p) > 0 {
		return p
	}
	return c.Phases
}

func hasPhase(list []string, name string) bool {
	return slices.ContainsFunc(list, func(p string) bool { return strings.EqualFold(p, name) })
}

// BoardSettings è la configurazione della board di uno spazio.
type BoardSettings struct {
	Columns  []BoardColumn `json:"columns"`
	Swimlane string        `json:"swimlane"`            // none | assignee | epic | priority
	Types    []string      `json:"types"`               // tipi delle card
	DoneDays int           `json:"done_days"`           // le card chiuse restano visibili per N giorni (fuori dagli sprint)
	Custom   bool          `json:"custom"`              // false = colonne di default dalle fasi dei processi
	Model    string        `json:"model,omitempty"`     // modello applicato (scrum, kanban, support) o vuoto
	NoSprint bool          `json:"no_sprint,omitempty"` // flusso continuo: la board non mostra gli sprint
	Sort     string        `json:"sort,omitempty"`      // "" = ordine manuale, "due" = per scadenza
}

// columnOf è la colonna di una card (per tipo e fase), -1 se la fase non ha colonna.
func (st *BoardSettings) columnOf(typ, phase string) int {
	for i, c := range st.Columns {
		if hasPhase(c.phasesFor(typ), phase) {
			return i
		}
	}
	return -1
}

var swimlanes = []string{"none", "assignee", "epic", "priority"}

// defaultColumns: le fasi dei processi dei tipi, unite per nome, nell'ordine (da fare, in
// corso, fatto); le fasi annullate restano fuori dalla board.
func defaultColumns(ctx context.Context, tx pgx.Tx, types []string) ([]BoardColumn, error) {
	rank := map[string]int{"todo": 0, "in_progress": 1, "done": 2}
	type ph struct {
		name string
		cat  int
	}
	var list []ph
	index := func(name string) int {
		return slices.IndexFunc(list, func(p ph) bool { return strings.EqualFold(p.name, name) })
	}
	for _, tk := range types {
		t, err := engine.LoadType(ctx, tx, tk)
		if errors.Is(err, engine.ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		// Una fase nuova di un altro tipo va subito dopo la fase che la precede nel suo processo.
		at := -1
		for _, st := range t.States {
			c, ok := rank[st.Category]
			if !ok {
				continue
			}
			if i := index(st.Name); i >= 0 {
				at = i
				continue
			}
			pos := len(list)
			if at >= 0 {
				pos = at + 1
			}
			list = slices.Insert(list, pos, ph{name: st.Name, cat: c})
			at = pos
		}
	}
	slices.SortStableFunc(list, func(a, b ph) int { return a.cat - b.cat })
	out := make([]BoardColumn, 0, len(list))
	for _, p := range list {
		out = append(out, BoardColumn{Name: p.name, Phases: []string{p.name}})
	}
	return out, nil
}

// boardOrder: ordine manuale, o per scadenza (la più vicina prima) se il modello lo chiede.
func boardOrder(st *BoardSettings) string {
	if st.Sort == "due" {
		return `e.due_at nulls last, e.rank collate "C" nulls last, e.number`
	}
	return `e.rank collate "C" nulls last, e.number`
}

func boardKey(spaceID string) string { return "board:" + spaceID }

// Settings restituisce la configurazione della board (quella di default se non salvata).
func (s *Service) Settings(ctx context.Context, tx pgx.Tx, spaceID string) (*BoardSettings, error) {
	raw, err := boardsql.New(tx).BoardViewSettings(ctx, boardKey(spaceID))
	st := &BoardSettings{}
	if err == nil {
		if err := json.Unmarshal(raw, st); err != nil {
			return nil, err
		}
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	// Solo tipi del lavoro non archiviati: un tipo archiviato sparisce dalla board.
	current, err := core.WorkItemTypes(ctx, tx, true)
	if err != nil {
		return nil, err
	}
	if len(st.Types) == 0 {
		if st.Types, err = core.WorkItemTypes(ctx, tx, false); err != nil {
			return nil, err
		}
	} else {
		st.Types = slices.DeleteFunc(st.Types, func(t string) bool { return !slices.Contains(current, t) })
	}
	if !slices.Contains(swimlanes, st.Swimlane) || (st.Swimlane == "epic" && !slices.Contains(current, core.TypeEpic)) {
		st.Swimlane = "none"
	}
	if core.TypeArchived(ctx, tx, core.TypeSprint) {
		st.NoSprint = true // senza il tipo sprint la board è un flusso continuo
	}
	if st.DoneDays <= 0 {
		st.DoneDays = 14
	}
	if !st.Custom || len(st.Columns) == 0 {
		cols, err := defaultColumns(ctx, tx, st.Types)
		if err != nil {
			return nil, err
		}
		// I limiti WIP salvati valgono anche sulle colonne di default (per nome).
		for i := range cols {
			for _, c := range st.Columns {
				if strings.EqualFold(c.Name, cols[i].Name) {
					cols[i].WIP = c.WIP
				}
			}
		}
		st.Columns = cols
	}
	return st, nil
}

// SaveSettings salva la configurazione della board.
func (s *Service) SaveSettings(ctx context.Context, tx pgx.Tx, actor engine.Actor, spaceKey string, in BoardSettings) (*BoardSettings, error) {
	sp, err := core.LoadSpace(ctx, tx, spaceKey)
	if err != nil {
		return nil, err
	}
	if ok, err := core.CanManageSpace(ctx, tx, actor, sp.ID); err != nil || !ok {
		return nil, core.FirstErr(err, engine.ErrForbidden)
	}
	if err := validateSettings(ctx, tx, &in, true); err != nil {
		return nil, err
	}
	if err := s.storeSettings(ctx, tx, sp.ID, sp.Key, sp.Name, in); err != nil {
		return nil, err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "board.settings", EntityType: "space", EntityID: sp.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP},
		core.BoardSettingsAuditDTO{Swimlane: in.Swimlane, Columns: len(in.Columns)}); err != nil {
		return nil, err
	}
	return s.Settings(ctx, tx, sp.ID)
}

// validateSettings controlla la configurazione (nomi, WIP, swimlane, tipi). requirePhases: ogni
// colonna di una board personalizzata deve avere almeno una fase (la bozza può essere incompleta).
func validateSettings(ctx context.Context, tx pgx.Tx, in *BoardSettings, requirePhases bool) error {
	if !slices.Contains(swimlanes, in.Swimlane) {
		return engine.InvalidCode("validation.work.swimlane_invalid", "swimlane", "swimlane: none, assignee, epic o priority")
	}
	allowed, err := core.WorkItemTypes(ctx, tx, true)
	if err != nil {
		return err
	}
	for _, t := range in.Types {
		if !slices.Contains(allowed, t) {
			return engine.InvalidValue("types", "tipo %q non ammesso sulla board", t)
		}
	}
	if in.DoneDays < 0 || in.DoneDays > 365 {
		return engine.OutOfRange("done_days", 0, 365, "tra 0 e 365 giorni")
	}
	if in.Sort != "" && in.Sort != "due" {
		return engine.InvalidCode("validation.board.sort_invalid", "sort", "ordinamento: manuale o per scadenza")
	}
	if len(in.Columns) > 20 {
		return engine.InvalidCode("validation.work.columns_too_many", "columns", "al massimo 20 colonne")
	}
	return validateColumns(in, requirePhases)
}

// validateColumns controlla nome, WIP, fasi e colore di ogni colonna e normalizza i nomi.
func validateColumns(in *BoardSettings, requirePhases bool) error {
	names := map[string]bool{}
	for i, c := range in.Columns {
		c.Name = strings.TrimSpace(c.Name)
		if c.Name == "" || len(c.Name) > 60 {
			return engine.TooLong("columns", 60, "colonna %d: nome obbligatorio (massimo 60 caratteri)", i+1)
		}
		if names[strings.ToLower(c.Name)] {
			return engine.InvalidParams("validation.work.column_duplicate", "columns", map[string]any{"name": c.Name}, "due colonne con il nome %q", c.Name)
		}
		names[strings.ToLower(c.Name)] = true
		if c.WIP < 0 || c.WIP > 999 {
			return engine.InvalidParams("validation.work.column_wip", "columns", map[string]any{"name": c.Name}, "colonna %q: limite WIP tra 0 (nessuno) e 999", c.Name)
		}
		if requirePhases && in.Custom && len(c.Phases) == 0 {
			return engine.InvalidParams("validation.work.column_no_phase", "columns", map[string]any{"name": c.Name}, "colonna %q: indica almeno una fase", c.Name)
		}
		in.Columns[i].Name = c.Name
		if len(c.Color) > 20 {
			return engine.TooLong("columns", 20, "colonna %d: colore troppo lungo", i+1)
		}
		for tk := range c.TypePhases {
			if !slices.Contains(in.Types, tk) {
				return engine.InvalidParams("validation.board.type_unknown", "columns", map[string]any{"name": c.Name, "type": tk}, "colonna %q: il tipo %q non è sulla board", c.Name, tk)
			}
		}
	}
	return nil
}

// storeSettings scrive la configurazione pubblicata della board dello spazio.
func (s *Service) storeSettings(ctx context.Context, tx pgx.Tx, spaceID, spaceKey, spaceName string, in BoardSettings) error {
	raw, _ := json.Marshal(in)
	return boardsql.New(tx).StoreBoardView(ctx, boardsql.StoreBoardViewParams{ID: db.NewID(), Name: "Board " + spaceKey, Settings: raw,
		SpaceID: spaceID, SystemKey: boardKey(spaceID)})
}

// Card è una card della board, in forma compatta (migliaia per risposta).
type Card struct {
	ID       string       `json:"id"`
	Key      string       `json:"key"`
	Title    string       `json:"title"`
	Type     string       `json:"type"`
	State    string       `json:"state"`
	Col      int          `json:"col"`            // indice della colonna
	Lane     string       `json:"lane,omitempty"` // valore della swimlane ("" = senza)
	Assignee string       `json:"assignee,omitempty"`
	Priority string       `json:"priority,omitempty"` // id dell'opzione
	Points   *float64     `json:"points,omitempty"`
	Estimate *int64       `json:"estimate,omitempty"` // minuti
	Parent   string       `json:"parent,omitempty"`
	Epic     string       `json:"epic,omitempty"`
	Children int          `json:"children,omitempty"`
	Done     int          `json:"children_done,omitempty"`
	Version  int          `json:"version"`
	Resolved bool         `json:"resolved,omitempty"`
	Tags     []engine.Tag `json:"tags,omitempty"` // etichette
}

// ColumnView è una colonna con i conteggi.
type ColumnView struct {
	BoardColumn
	Count    int    `json:"count"`
	Category string `json:"category"`
	Over     bool   `json:"over"` // limite WIP superato
}

// Lane è una swimlane.
type Lane struct {
	Key   string `json:"key"`
	Name  string `json:"name"`
	Color string `json:"color,omitempty"`
	// Count: le card della corsia, comprese quelle che la board paginata non ha ancora caricato. Manca nelle pagine di una
	// sola colonna.
	Count int `json:"count"`
}

// Option è un'opzione di un campo (priorità).
type Option struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Color string `json:"color"`
}

// SprintRef è uno sprint selezionabile sulla board.
type SprintRef struct {
	ID       string  `json:"id"`
	Key      string  `json:"key"`
	Title    string  `json:"title"`
	State    string  `json:"state"`
	Category string  `json:"category"`
	Start    *string `json:"start"`
	End      *string `json:"end"`
}

// Board è la board di uno spazio.
type Board struct {
	Space      epic.Ref            `json:"space"`
	Team       *string             `json:"team"`
	Settings   *BoardSettings      `json:"settings"`
	Columns    []ColumnView        `json:"columns"`
	Lanes      []Lane              `json:"lanes"`
	Cards      []Card              `json:"cards"`
	Hidden     int                 `json:"hidden"` // card in fasi senza colonna (es. annullate)
	Members    map[string]string   `json:"members"`
	Epics      map[string]epic.Ref `json:"epics"`
	Priorities []Option            `json:"priorities"`
	// CreateTypes: i tipi della board che «Nuovo elemento» propone, nell'ordine della board.
	CreateTypes []core.CreateType `json:"create_types"`
	// TypeStates: le fasi del processo di ogni tipo della board (annullate escluse): il menu «Sposta» offre di una
	// card solo le colonne che il suo processo ha davvero.
	TypeStates map[string][]string `json:"type_states"`
	Sprints    []SprintRef         `json:"sprints"`
	Sprint     *SprintRef          `json:"sprint"` // sprint mostrato (nil = tutto lo spazio)
	CanManage  bool                `json:"can_manage"`
	CanWork    bool                `json:"can_work"`
	Truncated  bool                `json:"truncated"`
	// Lead e AccessFrom: come nel backlog (il referente gestisce gli sprint; chi concede la modifica).
	Lead       bool     `json:"lead"`
	AccessFrom []string `json:"access_from"`
	// Paged: la board legge tutto lo spazio (nessuno sprint) ed è paginata per colonna: Cards ha le
	// prime PageSize card di ogni colonna (nell'ordine della board) e Columns[].Count è il totale esatto.
	// Le successive si chiedono con col e after (BoardQuery).
	Paged    bool `json:"paged,omitempty"`
	PageSize int  `json:"page_size,omitempty"`
}

// BoardPageSize è il numero di card per colonna nella board paginata (chiedibile fino a BoardMaxPage).
const (
	BoardPageSize = 50
	BoardMaxPage  = 200
)

// BoardLimit è il massimo di card per risposta: oltre si chiede di filtrare.
const BoardLimit = 20000

// BoardQuery: q = query del linguaggio, sprint = chiave dello sprint, "all" o vuoto (lo
// sprint attivo se c'è), swimlane = sostituisce quella salvata.
//
// Senza sprint (la board legge tutto lo spazio) la risposta è paginata per colonna: Col (indice)
// con After (id dell'ultima card già ricevuta della colonna) dà le successive Limit card di quella
// colonna, solo quelle (Columns resta con i conteggi esatti).
type BoardQuery struct {
	Q        string
	Sprint   string
	Swimlane string
	Col      *int
	After    string
	Limit    int
	// Plans restringe le card ai piani di rilascio scelti.
	Plans core.PlanFilter
}

// Itoa scrive un intero in decimale.
func Itoa(n int) string { return strconv.Itoa(n) }

// MoveInput sposta una card: in un'altra colonna (passaggio di fase secondo il processo),
// tra due card (ordine manuale) e in un'altra swimlane (assegnatario, epic o priorità).
type MoveInput struct {
	Element string  `json:"element"`
	Column  *int    `json:"column"`  // indice della colonna di arrivo; nil = stessa
	Comment string  `json:"comment"` // motivazione, per i passaggi che la chiedono
	After   string  `json:"after"`   // id della card che precede
	Before  string  `json:"before"`  // id della card che segue
	Lane    *string `json:"lane"`    // valore della swimlane di arrivo; nil = stessa
	Swim    string  `json:"swimlane"`
}

// MoveResult è l'esito dello spostamento.
type MoveResult struct {
	Element *engine.Element `json:"element"`
	Rank    string          `json:"rank"`
	Phase   string          `json:"phase"`
}

// Move esegue lo spostamento in una sola transazione: se il passaggio di fase è bloccato
// (gate, ruoli, motivazione mancante, passaggio non previsto) non cambia niente e l'errore
// spiega perché; la card torna al suo posto.
func (s *Service) Move(ctx context.Context, tx pgx.Tx, actor engine.Actor, spaceKey string, in MoveInput) (*MoveResult, error) {
	sp, err := core.LoadSpace(ctx, tx, spaceKey)
	if err != nil {
		return nil, err
	}
	el, actor, err := s.WorkItem(ctx, tx, actor, in.Element)
	if err != nil {
		return nil, err
	}
	if el.SpaceID != sp.ID {
		return nil, engine.InvalidParams("validation.work.element_not_in_space", "element", map[string]any{"key": el.Key, "space": sp.Key}, "%s non è nello spazio %s", el.Key, sp.Key)
	}
	res := &MoveResult{Phase: el.State}
	if in.Column != nil {
		if el, err = s.moveToColumn(ctx, tx, actor, sp.ID, el, in, res); err != nil {
			return nil, err
		}
	}
	if in.Lane != nil {
		if err := s.moveToLane(ctx, tx, actor, el, in); err != nil {
			return nil, err
		}
	}
	if in.After != "" || in.Before != "" {
		if res.Rank, err = core.PlaceBetween(ctx, tx, sp.ID, el.ID, in.After, in.Before); err != nil {
			return nil, err
		}
	}
	if res.Element, err = s.Eng.Get(ctx, tx, actor, el.ID); err != nil {
		return nil, err
	}
	return res, nil
}

// moveToColumn porta l'elemento nella colonna indicata, con la transizione verso la fase di arrivo se serve.
func (s *Service) moveToColumn(ctx context.Context, tx pgx.Tx, actor engine.Actor, spaceID string, el *engine.Element, in MoveInput, res *MoveResult) (*engine.Element, error) {
	st, err := s.Settings(ctx, tx, spaceID)
	if err != nil {
		return nil, err
	}
	if *in.Column < 0 || *in.Column >= len(st.Columns) {
		return nil, engine.NotFound("column", "", "colonna inesistente")
	}
	col := st.Columns[*in.Column]
	if !hasPhase(col.phasesFor(el.TypeKey), el.State) {
		to, err := s.targetPhase(ctx, tx, actor, el, col)
		if err != nil {
			return nil, err
		}
		if el, err = s.Eng.Transition(ctx, tx, actor, el.ID, to, in.Comment, engine.TransitionOpts{}); err != nil {
			return nil, err
		}
		res.Phase = el.State
	}
	return el, nil
}

// moveToLane applica lo spostamento di corsia secondo la swimlane della board.
func (s *Service) moveToLane(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, in MoveInput) error {
	switch in.Swim {
	case "assignee":
		if err := s.SetAssigneeOn(ctx, tx, actor, el, *in.Lane, 0); err != nil {
			return err
		}
	case "epic":
		if el.TypeKey == core.TypeTask {
			return engine.InvalidCode("validation.work.task_follows_story", "lane", "un task segue l'epic della sua story: sposta la story")
		}
		if err := s.SetParentOn(ctx, tx, actor, el, *in.Lane); err != nil {
			return err
		}
	case "priority":
		cur, _ := el.Fields[core.FieldPriority].(string)
		if cur != *in.Lane {
			var v any = *in.Lane
			if *in.Lane == "" {
				v = nil
			}
			fresh, err := s.Eng.Get(ctx, tx, actor, el.ID)
			if err != nil {
				return err
			}
			if _, err := s.Eng.Update(ctx, tx, actor, el.ID, engine.UpdateInput{Version: fresh.Version, Fields: map[string]any{core.FieldPriority: v}, Manual: true}); err != nil {
				return err
			}
		}
	case "", "none":
	default:
		return engine.InvalidValue("swimlane", "swimlane sconosciuta")
	}
	return nil
}

// SetRank mette l'elemento tra after e before (backlog e liste). Serve l'ordinamento del backlog
// (backlog.rank), non la pianificazione: vedi canRank.
func (s *Service) SetRank(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref, after, before string) (string, error) {
	el, err := s.WorkElement(ctx, tx, actor, ref, nil)
	if err != nil {
		return "", err
	}
	if ok, err := core.CanRank(ctx, tx, actor, el.SpaceID); err != nil || !ok {
		return "", core.FirstErr(err, engine.ErrForbidden)
	}
	if after == "" && before == "" {
		return "", engine.Required("after", "indica dopo quale (after) o prima di quale (before) elemento")
	}
	return core.PlaceBetween(ctx, tx, el.SpaceID, el.ID, after, before)
}
