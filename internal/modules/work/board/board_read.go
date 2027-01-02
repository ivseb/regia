package board

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/work/core"
	"regia/internal/modules/work/epic"
	"regia/internal/modules/work/internal/boardsql"
)

// GetBoard restituisce la board dello spazio.
func (s *Service) GetBoard(ctx context.Context, tx pgx.Tx, actor engine.Actor, spaceKey string, bq BoardQuery) (*Board, error) {
	if !actor.HasSomewhere("element.read") {
		return nil, engine.ErrForbidden
	}
	sp, err := core.LoadSpace(ctx, tx, spaceKey)
	if err != nil {
		return nil, err
	}
	st, err := s.Settings(ctx, tx, sp.ID)
	if err != nil {
		return nil, err
	}
	pickSwimlane(ctx, tx, st, bq)
	createTypes, err := core.CreateTypesOf(ctx, tx, st.Types)
	if err != nil {
		return nil, err
	}
	typeStates, err := boardTypeStates(ctx, tx, st.Types)
	if err != nil {
		return nil, err
	}
	out := &Board{CreateTypes: createTypes, TypeStates: typeStates, Space: epic.Ref{Key: sp.Key, Title: sp.Name}, Team: sp.Team, Settings: st, Lanes: []Lane{}, Cards: []Card{},
		Members: map[string]string{}, Epics: map[string]epic.Ref{}, Priorities: []Option{}}
	if err := boardAccess(ctx, tx, actor, sp.ID, out); err != nil {
		return nil, err
	}
	if err := pickBoardSprint(out, st, bq, sp.Key); err != nil {
		return nil, err
	}
	from, where, args, err := s.boardFilter(ctx, tx, actor, sp.ID, st, out, bq)
	if err != nil {
		return nil, err
	}
	bs := &boardScan{st: st, out: out, colCache: map[string]int{}, members: map[string]bool{}, epics: map[string]bool{}, lanes: map[string]int{},
		cats: make([]string, len(st.Columns)), counts: make([]int, len(st.Columns))}
	out.Paged = out.Sprint == nil
	if err := checkBoardColumn(bq, out, st); err != nil {
		return nil, err
	}
	if err := s.boardReadCards(ctx, tx, bs, bq, from, where, args); err != nil {
		return nil, err
	}
	if err := attachCardTags(ctx, tx, actor.MemberID, out.Cards); err != nil {
		return nil, err
	}
	for i, col := range st.Columns {
		cv := ColumnView{BoardColumn: col, Count: bs.counts[i], Category: bs.cats[i]}
		cv.Over = col.WIP > 0 && bs.counts[i] > col.WIP
		if cv.Phases == nil {
			cv.Phases = []string{}
		}
		out.Columns = append(out.Columns, cv)
	}
	if err := s.BoardLabels(ctx, tx, sp.ID, out, bs.members, bs.epics); err != nil {
		return nil, err
	}
	for i := range out.Lanes {
		out.Lanes[i].Count = bs.lanes[out.Lanes[i].Key]
	}
	return out, nil
}

// pickSwimlane usa la swimlane richiesta se è ammessa (l'epic solo se il tipo non è archiviato).
func pickSwimlane(ctx context.Context, tx pgx.Tx, st *BoardSettings, bq BoardQuery) {
	if bq.Swimlane != "" && slices.Contains(swimlanes, bq.Swimlane) && (bq.Swimlane != "epic" || !core.TypeArchived(ctx, tx, core.TypeEpic)) {
		st.Swimlane = bq.Swimlane
	}
}

// checkBoardColumn controlla che la pagina per colonna sia richiesta senza sprint e su una colonna esistente.
func checkBoardColumn(bq BoardQuery, out *Board, st *BoardSettings) error {
	if bq.Col != nil && !out.Paged {
		return engine.InvalidCode("validation.board.page_needs_all", "col", "le pagine per colonna valgono solo senza sprint (tutto lo spazio)")
	}
	if bq.Col != nil && (*bq.Col < 0 || *bq.Col >= len(st.Columns)) {
		return engine.NotFound("column", "", "colonna inesistente")
	}
	return nil
}

// boardTypeStates elenca per ogni tipo della board le fasi non annullate.
func boardTypeStates(ctx context.Context, tx pgx.Tx, types []string) (map[string][]string, error) {
	typeStates := map[string][]string{}
	for _, tk := range types {
		t, err := engine.LoadType(ctx, tx, tk)
		if errors.Is(err, engine.ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		names := []string{}
		for _, state := range t.States {
			if state.Category != "cancelled" {
				names = append(names, state.Name)
			}
		}
		typeStates[tk] = names
	}
	return typeStates, nil
}

// boardAccess compila in out i permessi di chi guarda e gli sprint dello spazio.
func boardAccess(ctx context.Context, tx pgx.Tx, actor engine.Actor, spaceID string, out *Board) error {
	var err error
	if out.CanManage, err = core.CanManageSpace(ctx, tx, actor, spaceID); err != nil {
		return err
	}
	if out.CanWork, err = core.CanWork(ctx, tx, actor, spaceID); err != nil {
		return err
	}
	out.AccessFrom = []string{}
	if out.Lead, err = core.LeadsSpace(ctx, tx, actor, spaceID); err != nil {
		return err
	}
	if !out.CanWork {
		if out.AccessFrom, err = core.GrantersOf(ctx, tx, actor); err != nil {
			return err
		}
	}
	if out.Sprints, err = SprintsOf(ctx, tx, spaceID, false); err != nil {
		return err
	}
	return nil
}

// pickBoardSprint sceglie lo sprint mostrato: quello richiesto, o quello in corso se non si chiede «all».
func pickBoardSprint(out *Board, st *BoardSettings, bq BoardQuery, spaceKey string) error {
	switch strings.ToLower(strings.TrimSpace(bq.Sprint)) {
	case "all":
	case "":
		for i := range out.Sprints {
			if st.NoSprint { // flusso continuo: la board è tutto lo spazio
				break
			}
			if out.Sprints[i].Category == "in_progress" {
				out.Sprint = &out.Sprints[i]
				break
			}
		}
	default:
		for i := range out.Sprints {
			if strings.EqualFold(out.Sprints[i].Key, bq.Sprint) {
				out.Sprint = &out.Sprints[i]
			}
		}
		if out.Sprint == nil {
			return engine.NotFound("sprint", "sprint", "sprint %s inesistente nello spazio %s", bq.Sprint, spaceKey)
		}
	}
	return nil
}

// boardFilter costruisce «from», «where» e parametri delle card della board (sprint o spazio, più il filtro dell'utente).
func (s *Service) boardFilter(ctx context.Context, tx pgx.Tx, actor engine.Actor, spaceID string, st *BoardSettings, out *Board, bq BoardQuery) (string, string, []any, error) {
	tids, err := core.TypeIDs(ctx, tx, st.Types)
	if err != nil {
		return "", "", nil, err
	}
	ids := make([]string, 0, len(tids))
	for _, id := range tids {
		ids = append(ids, id)
	}
	args := []any{spaceID, ids}
	where := `e.space_id = $1 and e.type_id = any($2::uuid[]) and e.deleted_at is null and not e.is_draft
		and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))`
	// Con uno sprint le card si cercano partendo dai suoi elementi (le relazioni «pianificato in») e
	// non da tutti gli elementi dello spazio, che con 300.000 elementi sono migliaia e il piano li
	// leggeva tutti (26 ms per 209 card, ora 11). Senza sprint («tutti») la lettura dello spazio resta
	// la più veloce: provato a partire dagli aperti e dai chiusi da poco, costava di più (36 contro 29 ms).
	from := `elements e`
	if out.Sprint != nil {
		args = append(args, out.Sprint.ID)
		from = `(select r.source_id as id from relations r join relation_types rt on rt.tenant_id = r.tenant_id and rt.id = r.type_id and rt.key = 'planned_in'
			where r.target_id = $3) ids
		join elements e on e.id = ids.id`
	} else {
		args = append(args, time.Now().AddDate(0, 0, -st.DoneDays))
		where += ` and (e.resolved_at is null or e.resolved_at >= $3)`
	}
	if strings.TrimSpace(bq.Q) != "" {
		pred, a, err := s.Eng.QueryPredicate(ctx, tx, actor, bq.Q, args)
		if err != nil {
			return "", "", nil, err
		}
		where += " and " + pred
		args = a
	}
	pred, args := bq.Plans.Predicate("e.id", args)
	return from, where + pred, args, nil
}

// SQL testuale: il filtro dell'utente (linguaggio di ricerca) è un predicato con parametri posizionali già numerati
// dal motore, e la stessa query serve la board intera, per sprint e per pagina con «from» e «where» diversi.
const boardCardSelect = `
	select e.id::text, e.ref, e.title, t.key, coalesce(o.name, ''), coalesce(o.category, ''),
	       coalesce(e.assignee_id::text, ''), coalesce(e.fields->>'` + core.FieldPriority + `', ''),
	       case when jsonb_typeof(e.fields->'` + core.FieldPoints + `') = 'number' then (e.fields->>'` + core.FieldPoints + `')::float8 end,
	       case when jsonb_typeof(e.fields->'` + core.FieldEstimate + `') = 'number' then (e.fields->>'` + core.FieldEstimate + `')::float8::bigint end,
	       coalesce(e.parent_id::text, ''),
	       coalesce(case when pt.key = 'epic' then p.id::text end, case when gt.key = 'epic' then gp.id::text end, ''),
	       coalesce(ch.total, 0), coalesce(ch.done, 0), e.version, e.resolved_at is not null
	from %s
	join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
	join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id
	left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
	left join elements p on (p.confidential_root_id is null or conf_viewer_ok(p.confidential_root_id)) and p.tenant_id = e.tenant_id and p.id = e.parent_id
	left join element_types pt on pt.tenant_id = p.tenant_id and pt.id = p.type_id
	left join elements gp on (gp.confidential_root_id is null or conf_viewer_ok(gp.confidential_root_id)) and gp.tenant_id = p.tenant_id and gp.id = p.parent_id
	left join element_types gt on gt.tenant_id = gp.tenant_id and gt.id = gp.type_id
	left join lateral (
		select count(*)::int as total, count(*) filter (where co.category = 'done')::int as done
		from elements c left join options co on co.tenant_id = c.tenant_id and co.id = c.state_id
		where c.parent_id = e.id and c.deleted_at is null and (c.confidential_root_id is null or conf_viewer_ok(c.confidential_root_id)) and coalesce(co.category, '') <> 'cancelled') ch on true
	where %s
	order by %s
	limit $%d`

// boardScan raccoglie le card lette dalle righe e i conteggi per colonna; in modalità paginata conteggi e card nascoste vengono dai gruppi.
type boardScan struct {
	st       *BoardSettings
	out      *Board
	colCache map[string]int
	members  map[string]bool
	epics    map[string]bool
	lanes    map[string]int
	cats     []string
	counts   []int
}

// scan legge le card dalle righe e le assegna alle colonne.
func (b *boardScan) scan(rows pgx.Rows) error {
	var c Card
	var cat string
	_, err := pgx.ForEachRow(rows, []any{&c.ID, &c.Key, &c.Title, &c.Type, &c.State, &cat, &c.Assignee, &c.Priority, &c.Points, &c.Estimate,
		&c.Parent, &c.Epic, &c.Children, &c.Done, &c.Version, &c.Resolved}, func() error {
		ck := c.Type + "\x00" + strings.ToLower(c.State)
		col, ok := b.colCache[ck]
		if !ok {
			col = b.st.columnOf(c.Type, c.State)
			b.colCache[ck] = col
		}
		if col < 0 {
			if !b.out.Paged {
				b.out.Hidden++
			}
			return nil
		}
		c.Col = col
		if !b.out.Paged {
			b.counts[col]++
			if b.cats[col] == "" {
				b.cats[col] = cat
			}
		}
		if c.Assignee != "" {
			b.members[c.Assignee] = true
		}
		if c.Epic != "" {
			b.epics[c.Epic] = true
		}
		switch b.st.Swimlane {
		case "assignee":
			c.Lane = c.Assignee
		case "epic":
			c.Lane = c.Epic
		case "priority":
			c.Lane = c.Priority
		}
		if !b.out.Paged {
			b.lanes[c.Lane]++
		}
		b.out.Cards = append(b.out.Cards, c)
		c = Card{}
		return nil
	})
	return err
}

// boardReadCards legge le card: a pagine per colonna senza sprint, in un'unica query con tetto altrimenti.
func (s *Service) boardReadCards(ctx context.Context, tx pgx.Tx, bs *boardScan, bq BoardQuery, from, where string, args []any) error {
	out, st := bs.out, bs.st
	if out.Paged {
		return s.pagedCards(ctx, tx, bs, bq, from, where, args, boardCardSelect)
	}
	args = append(args, BoardLimit+1)
	rows, err := tx.Query(ctx, fmt.Sprintf(boardCardSelect, from, where, boardOrder(st), len(args)), args...)
	if err != nil {
		return err
	}
	if err := bs.scan(rows); err != nil {
		return err
	}
	if len(out.Cards) > BoardLimit {
		out.Cards = out.Cards[:BoardLimit]
		out.Truncated = true
	}
	return nil
}

// BoardLabels completa nomi delle persone, epic, priorità e swimlane.
func (s *Service) BoardLabels(ctx context.Context, tx pgx.Tx, spaceID string, out *Board, members, epics map[string]bool) error {
	q := boardsql.New(tx)
	// Persone: chi ha card, più i membri del team (per assegnare e per le swimlane vuote).
	people, err := q.BoardMembers(ctx, boardsql.BoardMembersParams{CardMembers: keysOf(members), SpaceID: spaceID})
	if err != nil {
		return err
	}
	order := make([]string, 0, len(people))
	for _, p := range people {
		out.Members[p.ID] = p.DisplayName
		order = append(order, p.ID)
	}
	// Epic dello spazio ancora aperti (swimlane e scelta del genitore) più quelli delle card.
	// Gli epic aperti dello spazio si leggono dall'indice (spazio, tipo) delle voci aperte; con
	// `id::text = any(...)` in OR Postgres scorreva tutta la tabella (700 ms su 300.000 elementi).
	epicRows, err := q.BoardEpics(ctx, boardsql.BoardEpicsParams{SpaceID: spaceID, CardEpics: keysOf(epics)})
	if err != nil {
		return err
	}
	epicOrder := make([]string, 0, len(epicRows))
	for _, e := range epicRows {
		out.Epics[e.ID] = epic.Ref{Key: e.Key, Title: e.Title, State: e.State}
		epicOrder = append(epicOrder, e.ID)
	}
	options, err := q.FieldOptions(ctx, core.FieldPriority)
	if err != nil {
		return err
	}
	for _, o := range options {
		out.Priorities = append(out.Priorities, Option(o))
	}
	switch out.Settings.Swimlane {
	case "assignee":
		for _, id := range order {
			out.Lanes = append(out.Lanes, Lane{Key: id, Name: out.Members[id]})
		}
		out.Lanes = append(out.Lanes, Lane{Key: "", Name: "Senza assegnatario"})
	case "epic":
		for _, id := range epicOrder {
			out.Lanes = append(out.Lanes, Lane{Key: id, Name: out.Epics[id].Key + " " + out.Epics[id].Title})
		}
		out.Lanes = append(out.Lanes, Lane{Key: "", Name: "Senza epic"})
	case "priority":
		for _, p := range out.Priorities {
			out.Lanes = append(out.Lanes, Lane{Key: p.ID, Name: p.Name, Color: p.Color})
		}
		out.Lanes = append(out.Lanes, Lane{Key: "", Name: "Senza priorità"})
	}
	return nil
}

func keysOf(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
