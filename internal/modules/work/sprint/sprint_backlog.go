package sprint

import (
	"context"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/work/board"
	"regia/internal/modules/work/core"
	"regia/internal/modules/work/epic"
	"regia/internal/modules/work/internal/boardsql"
)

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
	board.SprintRef
	Goal      string  `json:"goal"`
	Points    float64 `json:"points"`
	Done      float64 `json:"points_done"`
	Items     int     `json:"items"`
	DoneItems int     `json:"items_done"`
	// OpenItems: le voci che la chiusura sposta altrove (né chiuse né annullate).
	OpenItems int `json:"items_open"`
}

// Backlog è la pagina "Backlog e sprint" di uno spazio.
type Backlog struct {
	Space      epic.Ref            `json:"space"`
	Sprints    []SprintView        `json:"sprints"`
	Items      []BacklogItem       `json:"items"` // tutti: quelli con Sprint = "" sono il backlog
	Members    map[string]string   `json:"members"`
	Epics      map[string]epic.Ref `json:"epics"`
	Priorities []board.Option      `json:"priorities"`
	CanManage  bool                `json:"can_manage"`
	CanWork    bool                `json:"can_work"`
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
	CreateTypes []core.CreateType `json:"create_types"`
	// Solo con la paginazione (BacklogPage.Limit > 0): totale del backlog senza sprint (calcolato
	// con Offset = 0) e se dopo la pagina ce ne sono altri. Gli elementi degli sprint sono sempre tutti.
	BacklogTotal int  `json:"backlog_total,omitempty"`
	More         bool `json:"more,omitempty"`
	// EmptyEpics: gli epic aperti dello spazio senza story (per esempio quello appena nato da un work
	// package accettato): gli epic non stanno negli sprint, e senza questa lista non si vedevano.
	EmptyEpics []epic.Ref `json:"empty_epics"`
}

// BacklogPage chiede una pagina del solo backlog (gli elementi senza sprint); Limit = 0 è la
// risposta completa di sempre (fino a BoardLimit voci). Plans restringe le voci ai piani di rilascio scelti.
type BacklogPage struct {
	Limit, Offset int
	Plans         core.PlanFilter
}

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
	sp, err := core.LoadSpace(ctx, tx, spaceKey)
	if err != nil {
		return nil, err
	}
	out := &Backlog{Space: epic.Ref{Key: sp.Key, Title: sp.Name}, Items: []BacklogItem{}, Members: map[string]string{},
		Epics: map[string]epic.Ref{}, Priorities: []board.Option{}, Sprints: []SprintView{}}
	if err := backlogAccess(ctx, tx, actor, sp.ID, out); err != nil {
		return nil, err
	}
	sprintIDs, err := backlogSprints(ctx, tx, sp.ID, out)
	if err != nil {
		return nil, err
	}
	itemKeys, err := core.WorkItemTypes(ctx, tx, false)
	if err != nil {
		return nil, err
	}
	bst, err := s.Settings(ctx, tx, sp.ID)
	if err != nil {
		return nil, err
	}
	if out.CreateTypes, err = core.CreateTypesOf(ctx, tx, bst.Types); err != nil {
		return nil, err
	}
	tids, err := core.TypeIDs(ctx, tx, itemKeys)
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(tids))
	for _, id := range tids {
		ids = append(ids, id)
	}
	// Backlog: elementi aperti; negli sprint anche quelli chiusi.
	// Con la paginazione due letture: tutti gli elementi degli sprint e una pagina del resto.
	args := []any{sp.ID, ids, sprintIDs}
	base := `e.space_id = $1 and e.type_id = any($2::uuid[]) and e.deleted_at is null and not e.is_draft`
	if strings.TrimSpace(q) != "" {
		pred, a, err := s.Eng.QueryPredicate(ctx, tx, actor, q, args)
		if err != nil {
			return nil, err
		}
		base += " and " + pred
		args = a
	}
	pred, args := page.Plans.Predicate("e.id", args)
	base += pred
	rd := &backlogReader{tx: tx, out: out, sprintIDs: sprintIDs, members: map[string]bool{}, epics: map[string]bool{}}
	if err := rd.readPage(ctx, page, args, base); err != nil {
		return nil, err
	}
	if err := backlogSprintTotals(ctx, tx, out, sprintIDs); err != nil {
		return nil, err
	}
	if err := s.backlogFinish(ctx, tx, actor, sp.ID, out, rd); err != nil {
		return nil, err
	}
	return out, nil
}

// backlogAccess compila in out i permessi di chi guarda e gli ultimi sprint chiusi.
func backlogAccess(ctx context.Context, tx pgx.Tx, actor engine.Actor, spaceID string, out *Backlog) error {
	var err error
	if out.CanManage, err = core.CanManageSprints(ctx, tx, actor, spaceID); err != nil {
		return err
	}
	if out.CanWork, err = core.CanWork(ctx, tx, actor, spaceID); err != nil {
		return err
	}
	if out.CanRank, err = core.CanRank(ctx, tx, actor, spaceID); err != nil {
		return err
	}
	out.Closed, out.AccessFrom = []SprintView{}, []string{}
	if out.Lead, err = core.LeadsSpace(ctx, tx, actor, spaceID); err != nil {
		return err
	}
	if !out.CanWork {
		if out.AccessFrom, err = core.GrantersOf(ctx, tx, actor); err != nil {
			return err
		}
	}
	if out.CanManage {
		all, err := board.SprintsOf(ctx, tx, spaceID, true)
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
	sprints, err := board.SprintsOf(ctx, tx, spaceID, false)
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
	       coalesce(e.assignee_id::text, ''), coalesce(e.fields->>'`+core.FieldPriority+`', ''),
	       case when jsonb_typeof(e.fields->'`+core.FieldPoints+`') = 'number' then (e.fields->>'`+core.FieldPoints+`')::float8 end,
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
		a := append(append([]any{}, args...), board.BoardLimit+1)
		err = rd.read(ctx, backlogOpenIDs+` union `+backlogPlanned, base+` and (e.resolved_at is null or pl.target_id = any($3::uuid[]))`, `limit $`+board.Itoa(len(a)), a)
		if err != nil {
			return err
		}
		if len(rd.out.Items) > board.BoardLimit {
			rd.out.Items, rd.out.Truncated = rd.out.Items[:board.BoardLimit], true
		}
	} else {
		page.Limit = min(page.Limit, BacklogMaxPage)
		a := append(append([]any{}, args...), board.BoardLimit)
		if err = rd.read(ctx, backlogPlanned, base+` and pl.target_id = any($3::uuid[])`, `limit $`+board.Itoa(len(a)), a); err != nil {
			return err
		}
		nSprint := len(rd.out.Items)
		backlogWhere := base + ` and e.resolved_at is null and (pl.target_id is null or pl.target_id <> all($3::uuid[]))`
		a = append(append([]any{}, args...), page.Limit+1, max(page.Offset, 0))
		if err = rd.read(ctx, backlogOpenIDs, backlogWhere, `limit $`+board.Itoa(len(a)-1)+` offset $`+board.Itoa(len(a)), a); err != nil {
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

// backlogSprintTotals compila voci e punti di ogni sprint. Contano tutte le voci dello sprint, anche quelle che il
// filtro nasconde: chi chiude lo sprint le sposta tutte e deve saperlo.
func backlogSprintTotals(ctx context.Context, tx pgx.Tx, out *Backlog, sprintIDs []string) error {
	if len(sprintIDs) == 0 {
		return nil
	}
	relID, err := core.RelationTypeID(ctx, tx, core.RelPlannedIn)
	if err != nil {
		return err
	}
	rows, err := boardsql.New(tx).SprintTotals(ctx, boardsql.SprintTotalsParams{PointsField: core.FieldPoints, SprintIds: sprintIDs, TypeID: relID})
	if err != nil {
		return err
	}
	totals := make(map[string]boardsql.SprintTotalsRow, len(rows))
	for _, r := range rows {
		totals[r.SprintID] = r
	}
	for i := range out.Sprints {
		v := &out.Sprints[i]
		r := totals[v.ID]
		v.Items, v.DoneItems, v.OpenItems, v.Points, v.Done = int(r.Items), int(r.ItemsDone), int(r.ItemsOpen), r.Points, r.PointsDone
	}
	return nil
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
	b := &board.Board{Members: out.Members, Epics: out.Epics, Priorities: out.Priorities, Settings: &board.BoardSettings{Swimlane: "none"}}
	if err := s.BoardLabels(ctx, tx, spaceID, b, rd.members, rd.epics); err != nil {
		return err
	}
	out.Priorities = b.Priorities
	empty, err := boardsql.New(tx).EmptyEpics(ctx, spaceID)
	if err != nil {
		return err
	}
	out.EmptyEpics = make([]epic.Ref, len(empty))
	for i, e := range empty {
		out.EmptyEpics[i] = epic.Ref(e)
	}
	return nil
}
