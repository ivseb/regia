package items

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/work/core"
	"regia/internal/modules/work/epic"
	"regia/internal/modules/work/internal/boardsql"
	"regia/internal/platform/audit"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

// ItemInput crea un elemento di lavoro in uno spazio di team.
type ItemInput struct {
	Type       string         `json:"type"` // epic | story | task | bug
	Title      string         `json:"title"`
	Body       string         `json:"body_text"`
	ParentID   string         `json:"parent"` // chiave o id
	AssigneeID string         `json:"assignee_id"`
	Sprint     string         `json:"sprint"` // chiave o id dello sprint; vuoto = backlog
	Fields     map[string]any `json:"fields"` // campi personalizzati: le chiavi dipendono dalla configurazione del tipo
	Top        bool           `json:"top"`    // in cima al backlog invece che in fondo
}

// CreateItem crea un elemento di lavoro (epic, story, task, bug o un tipo del modulo work) nello spazio, in fondo (o in cima) all'ordine.
func (s *Service) CreateItem(ctx context.Context, tx pgx.Tx, actor engine.Actor, spaceKey string, in ItemInput) (*engine.Element, error) {
	sp, err := core.LoadSpace(ctx, tx, spaceKey)
	if err != nil {
		return nil, err
	}
	if actor, err = core.WorkActor(ctx, tx, actor, sp.ID); err != nil {
		return nil, err
	}
	kinds, err := core.WorkItemTypes(ctx, tx, true)
	if err != nil {
		return nil, err
	}
	if !slices.Contains(kinds, in.Type) {
		return nil, engine.InvalidParams("validation.work.item_type_invalid", "type", map[string]any{"types": strings.Join(kinds, ", ")}, "tipo non ammesso: %s", strings.Join(kinds, ", "))
	}
	allowed := core.ParentTypesOf(in.Type)
	parentID := ""
	if strings.TrimSpace(in.ParentID) != "" {
		p, err := s.Eng.Get(ctx, tx, actor, strings.TrimSpace(in.ParentID))
		if errors.Is(err, engine.ErrNotFound) {
			return nil, engine.NotFound("parent", "element", "elemento genitore inesistente")
		}
		if err != nil {
			return nil, err
		}
		if !slices.Contains(allowed, p.TypeKey) || p.SpaceID != sp.ID {
			return nil, engine.InvalidParams("validation.work.parent_type", "parent", map[string]any{"type": in.Type, "parents": strings.Join(allowed, " o ")}, "un elemento %s sta sotto %s dello stesso spazio", in.Type, strings.Join(allowed, " o "))
		}
		parentID = p.ID
	}
	el, err := s.Eng.Create(ctx, tx, actor, engine.CreateInput{SpaceKey: sp.Key, TypeKey: in.Type, Title: in.Title,
		BodyText: in.Body, Fields: in.Fields, AssigneeID: in.AssigneeID, ParentID: parentID})
	if err != nil {
		if strings.Contains(err.Error(), "foreign key") {
			return nil, engine.InvalidCode("validation.member_not_found", "assignee_id", "membro inesistente")
		}
		return nil, err
	}
	// fillRanks mette il nuovo elemento in fondo; con Top va in cima.
	if err := core.FillRanksIn(ctx, tx, sp.ID); err != nil {
		return nil, err
	}
	if in.Top {
		q := boardsql.New(tx)
		first, err := q.RankFirstExcept(ctx, boardsql.RankFirstExceptParams{SpaceID: sp.ID, ElementID: el.ID})
		if err != nil {
			return nil, err
		}
		if err := q.SetRankByID(ctx, boardsql.SetRankByIDParams{ID: el.ID, Rank: core.RankBetween("", sqlval.Deref(first))}); err != nil {
			return nil, err
		}
	}
	if strings.TrimSpace(in.Sprint) != "" {
		if err := s.PlanIn(ctx, tx, actor, el, in.Sprint); err != nil {
			return nil, err
		}
	}
	return s.Eng.Get(ctx, tx, actor, el.ID)
}

// WorkItem carica un elemento di lavoro (epic, story, task, bug) verificando che l'attore
// possa lavorarci. Restituisce anche l'attore con cui fare l'operazione (workActor).
func (s *Service) WorkItem(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, types ...string) (*engine.Element, engine.Actor, error) {
	el, err := s.WorkElement(ctx, tx, actor, ref, types)
	if err != nil {
		return nil, actor, err
	}
	wa, err := core.WorkActor(ctx, tx, actor, el.SpaceID)
	if err != nil {
		return nil, actor, err
	}
	return el, wa, nil
}

// WorkElement legge l'elemento (con i permessi di lettura dell'attore) e verifica che sia di uno dei
// tipi ammessi (di partenza, il lavoro dei team); i permessi di scrittura li decide chi lo chiama.
func (s *Service) WorkElement(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, types []string) (*engine.Element, error) {
	el, err := s.Eng.Get(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	if len(types) == 0 {
		types = []string{core.AnyWork}
	}
	if ok, err := core.MatchesTypes(ctx, tx, el.TypeID, el.TypeKey, types); err != nil {
		return nil, err
	} else if !ok {
		names := core.ExpandTypes(ctx, tx, types)
		return nil, engine.InvalidParams("validation.work.element_type_only", "element", map[string]any{"types": names}, "operazione possibile solo su %s", names)
	}
	return el, nil
}

// assignable: gli elementi a cui si può dare un responsabile persona. Oltre al lavoro dei team, le richieste
// («Prendi in carico»).
var assignable = []string{core.AnyWork, core.RequestType}

// Assignable dice se all'elemento si dà un assegnatario con SetAssignee (lavoro dei team e richieste).
func (s *Service) Assignable(ctx context.Context, tx pgx.Tx, el *engine.Element) (bool, error) {
	return core.MatchesTypes(ctx, tx, el.TypeID, el.TypeKey, assignable)
}

// SetAssignee cambia l'assegnatario (vuoto = nessuno). Version 0 = nessun controllo.
func (s *Service) SetAssignee(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref, memberID string, version int) (*engine.Element, error) {
	el, actor, err := s.WorkItem(ctx, tx, actor, ref, assignable...)
	if err != nil {
		return nil, err
	}
	return el, s.SetAssigneeOn(ctx, tx, actor, el, memberID, version)
}

// SetAssigneeOn assegna l'elemento già letto a una persona, o lo libera con un id vuoto, controllando la versione.
func (s *Service) SetAssigneeOn(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, memberID string, version int) error {
	if version != 0 && version != el.Version {
		return engine.ErrConflict
	}
	if sqlval.Deref(el.AssigneeID) == memberID {
		return nil
	}
	if memberID != "" {
		ok, err := boardsql.New(tx).IsActiveMember(ctx, memberID)
		if err != nil {
			return err
		}
		if !ok {
			return engine.InvalidCode("validation.member_not_found", "member_id", "membro inesistente o non attivo")
		}
		if ok, err = boardsql.New(tx).SeesConfidential(ctx, boardsql.SeesConfidentialParams{ID: el.ID, MemberID: memberID}); err != nil {
			return err
		} else if !ok {
			return engine.InvalidCode("validation.assignee_cannot_read", "member_id", "l'elemento ha l'accesso ristretto e questa persona non è nell'elenco di chi lo vede")
		}
	}
	if err := boardsql.New(tx).SetAssignee(ctx, boardsql.SetAssigneeParams{ID: el.ID, AssigneeID: sqlval.OptionalString(memberID), UpdatedBy: sqlval.OptionalString(actor.MemberID)}); err != nil {
		return err
	}
	if err := engine.AddActivity(ctx, tx, el.ID, actor.MemberID, "work", "assignee", memberRef(ctx, tx, memberID), memberRef(ctx, tx, sqlval.Deref(el.AssigneeID))); err != nil {
		return err
	}
	return audit.AppendPayload(ctx, tx, audit.Event{Action: "element.assign", EntityType: el.TypeKey, EntityID: el.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, core.AssigneeDTO{AssigneeID: memberID})
}

// SetParentOn cambia il genitore (swimlane per epic sulla board), con la stessa gerarchia.
func (s *Service) SetParentOn(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, parentID string) error {
	return s.setParentIn(ctx, tx, actor, el, parentID, "lane")
}

// SetParent cambia l'elemento a cui appartiene (epic o story, secondo il tipo); vuoto = nessuno.
// Vale anche per i task, che dalla board si spostano seguendo la story.
func (s *Service) SetParent(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref, parent string) (*engine.Element, error) {
	el, actor, err := s.WorkItem(ctx, tx, actor, ref, core.AnyItem)
	if err != nil {
		return nil, err
	}
	if len(core.ParentTypesOf(el.TypeKey)) == 0 {
		return nil, engine.InvalidCode("validation.work.no_parent", "parent", "questo elemento non sta sotto nessun altro")
	}
	if parent = strings.TrimSpace(parent); parent != "" {
		// La chiave si risolve qui: setParent confronta gli identificatori.
		p, err := s.Eng.Get(ctx, tx, actor, parent)
		if err != nil {
			return nil, engine.NotFound("parent", "element", "elemento inesistente o non visibile")
		}
		parent = p.ID
	}
	if err := s.setParentIn(ctx, tx, actor, el, parent, "parent"); err != nil {
		return nil, err
	}
	return s.Eng.Get(ctx, tx, actor, el.ID)
}

func (s *Service) setParentIn(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, parentID, field string) error {
	if sqlval.Deref(el.ParentID) == parentID {
		return nil
	}
	if parentID != "" {
		p, err := s.Eng.Get(ctx, tx, actor, parentID)
		if err != nil {
			return engine.NotFound(field, "", "elemento inesistente")
		}
		if !slices.Contains(core.ParentTypesOf(el.TypeKey), p.TypeKey) || p.SpaceID != el.SpaceID {
			return engine.InvalidParams("validation.work.lane_parent", field, map[string]any{"type": el.TypeKey, "parent_type": p.TypeKey, "parent": p.Key}, "un elemento %s non può stare sotto %s %s", el.TypeKey, p.TypeKey, p.Key)
		}
	}
	if err := boardsql.New(tx).SetElementParent(ctx, boardsql.SetElementParentParams{ID: el.ID, ParentID: sqlval.OptionalString(parentID), UpdatedBy: sqlval.OptionalString(actor.MemberID)}); err != nil {
		return err
	}
	return engine.AddActivity(ctx, tx, el.ID, actor.MemberID, "work", "parent", elementRef(ctx, tx, parentID), elementRef(ctx, tx, sqlval.Deref(el.ParentID)))
}

// PlanInSprint pianifica l'elemento in uno sprint dello stesso spazio (vuoto = backlog) e,
// se indicati, lo mette tra after e before.
func (s *Service) PlanInSprint(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref, sprint, after, before string) (*engine.Element, error) {
	el, actor, err := s.WorkItem(ctx, tx, actor, ref, core.AnyItem)
	if err != nil {
		return nil, err
	}
	if err := s.PlanIn(ctx, tx, actor, el, sprint); err != nil {
		return nil, err
	}
	if after != "" || before != "" {
		if _, err := core.PlaceBetween(ctx, tx, el.SpaceID, el.ID, after, before); err != nil {
			return nil, err
		}
	}
	return s.Eng.Get(ctx, tx, actor, el.ID)
}

// PlanIn sostituisce lo sprint dell'elemento (al massimo uno). Uno sprint chiuso o annullato
// non riceve elementi nuovi.
func (s *Service) PlanIn(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, sprint string) error {
	relID, err := core.RelationTypeID(ctx, tx, core.RelPlannedIn)
	if err != nil {
		return err
	}
	q := boardsql.New(tx)
	current, err := q.CurrentPlannedIn(ctx, boardsql.CurrentPlannedInParams{SourceID: el.ID, TypeID: relID})
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	target := ""
	if strings.TrimSpace(sprint) != "" {
		sp, err := s.Eng.Get(ctx, tx, actor, strings.TrimSpace(sprint))
		if errors.Is(err, engine.ErrNotFound) {
			return engine.NotFound("sprint", "sprint", "sprint inesistente")
		}
		if err != nil {
			return err
		}
		if sp.TypeKey != core.TypeSprint || sp.SpaceID != el.SpaceID {
			return engine.InvalidParams("validation.work.sprint_other_space", "sprint", map[string]any{"sprint": sp.Key, "space": el.SpaceKey}, "%s non è uno sprint dello spazio %s", sp.Key, el.SpaceKey)
		}
		if sp.StateCategory == "done" || sp.StateCategory == "cancelled" {
			return engine.InvalidParams("validation.work.sprint_not_open", "sprint", map[string]any{"sprint": sp.Key, "state": strings.ToLower(sp.State)}, "lo sprint %s è %s: non riceve elementi", sp.Key, strings.ToLower(sp.State))
		}
		target = sp.ID
	}
	if current == target {
		return nil
	}
	if err := q.ClearPlannedIn(ctx, boardsql.ClearPlannedInParams{SourceID: el.ID, TypeID: relID}); err != nil {
		return err
	}
	if target != "" {
		if err := q.PlanItem(ctx, boardsql.PlanItemParams{ID: db.NewID(), TypeID: relID, SourceID: el.ID, TargetID: target, CreatedBy: sqlval.OptionalString(actor.MemberID)}); err != nil {
			return err
		}
	}
	return engine.AddActivity(ctx, tx, el.ID, actor.MemberID, "work", "sprint", elementRef(ctx, tx, target), elementRef(ctx, tx, current))
}

// ---------------------------------------------------------------------------
// Fatti per i gate dei processi

// ItemFacts: assegnatario, figli (aperti), sprint, ore registrate; per l'epic l'avanzamento.
func (s *Service) ItemFacts(ctx context.Context, tx pgx.Tx, el *engine.Element, f engine.Facts) error {
	facts, err := boardsql.New(tx).ItemFacts(ctx, boardsql.ItemFactsParams{AssigneeID: el.AssigneeID, ElementID: &el.ID})
	if err != nil {
		return err
	}
	f.Set("assignee", facts.Assignee)
	f.Set("children", int(facts.Children))
	f.Set("open_children", int(facts.OpenChildren))
	f.Set("sprint", facts.Sprint)
	f.Set("logged_hours", float64(facts.Minutes)/60)
	if el.TypeKey == core.TypeEpic {
		p, err := epic.EpicProgress(ctx, tx, []string{el.ID})
		if err != nil {
			return err
		}
		f.Set("progress", p.Percent)
	}
	return nil
}

// SprintFacts: date, altri sprint attivi nello spazio, elementi pianificati.
func (s *Service) SprintFacts(ctx context.Context, tx pgx.Tx, el *engine.Element, f engine.Facts) error {
	f.Set("start", el.StartAt)
	f.Set("end", el.DueAt)
	sf, err := boardsql.New(tx).SprintFacts(ctx, boardsql.SprintFactsParams{SpaceID: el.SpaceID, SprintID: el.ID})
	if err != nil {
		return err
	}
	f.Set("active_sprints", int(sf.Active))
	f.Set("items", int(sf.Items))
	f.Set("open_items", int(sf.OpenItems))
	return nil
}

// memberRef e elementRef danno id e nome (o chiave e titolo) per la storia; nil se vuoto.
func memberRef(ctx context.Context, tx pgx.Tx, id string) any {
	if id == "" {
		return nil
	}
	name, _ := boardsql.New(tx).MemberName(ctx, id)
	return core.MemberRefDTO{ID: id, Name: name}
}

func elementRef(ctx context.Context, tx pgx.Tx, id string) any {
	if id == "" {
		return nil
	}
	r, _ := boardsql.New(tx).ElementKeyTitle(ctx, id)
	return core.ElementRefDTO{ID: id, Key: r.Key, Title: r.Title}
}
