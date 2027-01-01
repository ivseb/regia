package plan

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/planning"
	"regia/internal/modules/projects/core"
	"regia/internal/modules/projects/gates"
	"regia/internal/modules/projects/internal/changesql"
	"regia/internal/modules/projects/internal/itemssql"
	"regia/internal/platform/audit"
	"regia/internal/platform/calendar"
	"regia/internal/platform/sqlval"
)

// DepInput è una dipendenza da un'altra voce dello stesso progetto (chiave o id).
type DepInput struct {
	Ref  string `json:"ref"`
	Kind string `json:"kind"` // fs (predefinita) | ss | ff
	Lag  int    `json:"lag"`
}

// ItemInput crea una voce di piano. Kind: work_package | plan_activity | milestone.
type ItemInput struct {
	Kind            string     `json:"kind"`
	Title           string     `json:"title"`
	BodyText        string     `json:"body_text"`
	PhaseID         string     `json:"phase_id"`
	ParentID        string     `json:"parent_id"` // work package dell'attività (chiave o id)
	Mode            *string    `json:"delivery_mode"`
	TeamID          *string    `json:"team_id"`
	ApplicationID   *string    `json:"application_id"`
	SupplierID      *string    `json:"supplier_id"`
	AssigneeID      *string    `json:"assignee_id"`
	EffortDays      *float64   `json:"estimate_effort_days"`
	Weight          *float64   `json:"weight"`
	Contractual     *bool      `json:"contractual"`
	Start           string     `json:"start"`
	End             string     `json:"end"`
	Date            string     `json:"date"` // milestone
	DependsOn       []DepInput `json:"depends_on"`
	impactID        string
	restartImpactID string
}

// CreateItem aggiunge una voce al piano del progetto.
func (s *Service) CreateItem(ctx context.Context, tx pgx.Tx, actor engine.Actor, projectRef string, in ItemInput) (*ItemView, error) {
	p, err := s.Project(ctx, tx, actor, projectRef)
	if err != nil {
		return nil, err
	}
	// Attività e milestone dentro una parte le aggiunge anche chi segue quella parte.
	part := ""
	if (in.Kind == core.TypeActivity || in.Kind == core.TypeMilestone) && in.ParentID != "" {
		part = ResolveID(ctx, tx, in.ParentID)
	}
	if ok, err := CanPlanPart(ctx, tx, actor, p.ID, part); err != nil || !ok {
		return nil, core.FirstErr(err, engine.ErrForbidden)
	}
	el, err := s.createItem(ctx, tx, actor, p.ID, in)
	if err != nil {
		return nil, err
	}
	if err := s.setDates(ctx, tx, el, in); err != nil {
		return nil, err
	}
	if len(in.DependsOn) > 0 {
		if err := s.replaceDeps(ctx, tx, actor, p.ID, el.ID, in.DependsOn); err != nil {
			return nil, err
		}
	}
	if err := engine.AddActivity(ctx, tx, p.ID, actor.MemberID, "plan", "item", core.ItemActivity{Item: el.Key, Kind: in.Kind}, nil); err != nil {
		return nil, err
	}
	if in.Kind == core.TypeWorkPackage {
		if err := s.notifyConflicts(ctx, tx, actor, p.ID); err != nil {
			return nil, err
		}
	}
	// Una voce nuova dopo la baseline è uno scostamento di perimetro.
	if in.Kind == core.TypeWorkPackage || in.Kind == core.TypeMilestone {
		if err := s.CheckTolerances(ctx, tx, actor, p.ID); err != nil {
			return nil, err
		}
	}
	return s.ItemView(ctx, tx, actor, el.ID)
}

func validTeam(ctx context.Context, tx pgx.Tx, id *string) error {
	if id == nil || *id == "" {
		return nil
	}
	ok, err := itemssql.New(tx).IsTeam(ctx, *id)
	if err != nil {
		return err
	}
	if !ok {
		return engine.InvalidCode("validation.team_not_found", "team_id", "team inesistente")
	}
	return nil
}

func validElement(ctx context.Context, tx pgx.Tx, id *string, typeKey, field, what string) error {
	if id == nil || *id == "" {
		return nil
	}
	ok, err := itemssql.New(tx).VisibleElement(ctx, itemssql.VisibleElementParams{ElementID: *id, TypeKey: typeKey})
	if err != nil {
		return err
	}
	if !ok {
		return engine.NotFound(field, what, "%s inesistente", what)
	}
	return nil
}

func validPhase(ctx context.Context, tx pgx.Tx, projectID, phaseID string) error {
	if phaseID == "" {
		return nil
	}
	ok, err := itemssql.New(tx).HasPhase(ctx, itemssql.HasPhaseParams{PhaseID: phaseID, ProjectID: projectID})
	if err != nil {
		return err
	}
	if !ok {
		return engine.NotFound("phase_id", "phase", "fase inesistente nel progetto")
	}
	return nil
}

// createItem crea la voce senza il controllo dei permessi (lo usano anche la nascita dalla
// richiesta e la migrazione). Il referente del team diventa «Referente del team» sul work package.
func (s *Service) createItem(ctx context.Context, tx pgx.Tx, actor engine.Actor, projectID string, in ItemInput) (*engine.Element, error) {
	if in.EffortDays != nil && *in.EffortDays < 0 {
		return nil, engine.InvalidCode("validation.not_negative", "estimate_effort_days", "non può essere negativa")
	}
	if in.Weight != nil && *in.Weight <= 0 {
		return nil, engine.InvalidCode("validation.projects.weight", "weight", "il peso deve essere maggiore di zero")
	}
	if err := validPhase(ctx, tx, projectID, in.PhaseID); err != nil {
		return nil, err
	}
	parent := projectID
	var wpID, wpPhase string
	switch in.Kind {
	case core.TypeWorkPackage:
		mode, err := workPackageMode(ctx, tx, in)
		if err != nil {
			return nil, err
		}
		in.Mode = &mode
	case core.TypeActivity, core.TypeMilestone:
		if in.ParentID != "" {
			pid, kind, err := core.ItemProject(ctx, tx, ResolveID(ctx, tx, in.ParentID))
			if err != nil && !errors.Is(err, engine.ErrNotFound) {
				return nil, err
			}
			if err != nil || pid != projectID || kind != core.TypeWorkPackage {
				return nil, engine.NotFound("parent_id", "work_package", "work package inesistente nel progetto")
			}
			wpID = ResolveID(ctx, tx, in.ParentID)
			parent = wpID
			phase, _ := itemssql.New(tx).PackagePhase(ctx, wpID)
			wpPhase = sqlval.Deref(phase)
		} else if in.Kind == core.TypeActivity {
			return nil, engine.Required("parent_id", "l'attività sta dentro un work package")
		}
	default:
		return nil, engine.InvalidValue("kind", "tipo di voce non ammesso (work_package, plan_activity, milestone)")
	}
	el, err := s.Eng.Create(ctx, tx, actor, engine.CreateInput{SpaceKey: core.SpaceKey, TypeKey: in.Kind, Title: in.Title,
		BodyText: in.BodyText, AssigneeID: sqlval.Deref(in.AssigneeID), ParentID: parent, DeferStart: true})
	if err != nil {
		return nil, err
	}
	if err := insertItemDetails(ctx, tx, actor, el.ID, projectID, wpID, wpPhase, in); err != nil {
		return nil, err
	}
	if _, err := s.Eng.StartProcess(ctx, tx, actor, el); err != nil {
		return nil, err
	}
	return el, audit.AppendPayload(ctx, tx, audit.Event{Action: "plan.item.create", EntityType: in.Kind, EntityID: el.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, core.ItemCreated{ProjectID: projectID})
}

// ResolveID trasforma una chiave (PRJ-12) nell'id; restituisce il riferimento com'è se non la trova.
func ResolveID(ctx context.Context, tx pgx.Tx, ref string) string {
	ref = strings.TrimSpace(ref)
	if engine.IsUUID(ref) {
		return ref
	}
	id, err := itemssql.New(tx).ResolveElement(ctx, ref)
	if err != nil {
		return ref
	}
	return id
}

func setTeamLead(ctx context.Context, tx pgx.Tx, actor engine.Actor, elementID, teamID string) error {
	if teamID == "" {
		return nil
	}
	lead, err := itemssql.New(tx).TeamManager(ctx, teamID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		return err
	}
	if lead == nil {
		return nil
	}
	return engine.SetStakeholder(ctx, tx, actor, elementID, "team_lead", *lead, "", true)
}

// setDates imposta le date indicate alla creazione (senza cascata: la voce è nuova).
func (s *Service) setDates(ctx context.Context, tx pgx.Tx, el *engine.Element, in ItemInput) error {
	var start, end time.Time
	switch {
	case in.Kind == core.TypeMilestone && in.Date != "":
		d, err := calendar.Parse(in.Date)
		if err != nil {
			return engine.DateInvalid("date", "data non valida, formato AAAA-MM-GG")
		}
		start, end = d, d
	case in.Start != "" && in.End != "":
		a, err1 := calendar.Parse(in.Start)
		b, err2 := calendar.Parse(in.End)
		if err1 != nil || err2 != nil {
			return engine.DateInvalid("start", "date non valide, formato AAAA-MM-GG")
		}
		if b.Before(a) {
			return engine.InvalidCode("validation.planning.end_before_start", "end", "la fine è prima dell'inizio")
		}
		start, end = a, b
		if in.Kind == core.TypeMilestone {
			start = end
		}
	default:
		return nil
	}
	return itemssql.New(tx).SetDates(ctx, itemssql.SetDatesParams{ID: el.ID, StartAt: &start, DueAt: &end})
}

// replaceDeps sostituisce le dipendenze della voce (solo voci dello stesso progetto, niente cicli).
func (s *Service) replaceDeps(ctx context.Context, tx pgx.Tx, actor engine.Actor, projectID, itemID string, deps []DepInput) error {
	q := itemssql.New(tx)
	if err := q.ClearDependencies(ctx, itemID); err != nil {
		return err
	}
	for _, d := range deps {
		kind := d.Kind
		if kind == "" {
			kind = planning.DepFS
		}
		if kind != planning.DepFS && kind != planning.DepSS && kind != planning.DepFF {
			return engine.InvalidCode("validation.projects.dep_kind", "depends_on", "tipo di dipendenza non ammesso (fs, ss, ff)")
		}
		if d.Lag < 0 || d.Lag > 365 {
			return engine.InvalidCode("validation.projects.dep_lag", "depends_on", "ritardo non ammesso (da 0 a 365 giorni lavorativi)")
		}
		depID := ResolveID(ctx, tx, d.Ref)
		pid, _, err := core.ItemProject(ctx, tx, depID)
		if errors.Is(err, engine.ErrNotFound) || (err == nil && pid != projectID) {
			return engine.InvalidParam("validation.projects.dep_unknown", "depends_on", "ref", d.Ref, "%q non è una voce di questo progetto", d.Ref)
		}
		if err != nil {
			return err
		}
		if depID == itemID {
			return engine.InvalidCode("validation.projects.dep_self", "depends_on", "una voce non può dipendere da sé stessa")
		}
		if err := q.SetDependency(ctx, itemssql.SetDependencyParams{
			SourceID: itemID, TargetID: depID, Kind: kind, Lag: int32(d.Lag), CreatedBy: sqlval.OptionalString(actor.MemberID),
		}); err != nil {
			return err
		}
	}
	// Niente cicli nel piano.
	el, err := s.Eng.Get(ctx, tx, engine.Actor{Permissions: []string{"element.read"}}, projectID)
	if err != nil {
		return err
	}
	p, err := s.LoadPlan(ctx, tx, el)
	if err != nil {
		return err
	}
	return planning.NewScheduler(p.Tasks()).CheckCycle()
}

// SetDependencies sostituisce le dipendenze di una voce.
func (s *Service) SetDependencies(ctx context.Context, tx pgx.Tx, actor engine.Actor, itemRef string, deps []DepInput) (*ItemView, error) {
	el, projectID, err := s.Item(ctx, tx, actor, itemRef)
	if err != nil {
		return nil, err
	}
	if ok, err := canPlanItem(ctx, tx, actor, projectID, el); err != nil || !ok {
		return nil, core.FirstErr(err, engine.ErrForbidden)
	}
	if err := s.replaceDeps(ctx, tx, actor, projectID, el.ID, deps); err != nil {
		return nil, err
	}
	if err := engine.AddActivity(ctx, tx, el.ID, actor.MemberID, "plan", "dependencies", deps, nil); err != nil {
		return nil, err
	}
	return s.ItemView(ctx, tx, actor, el.ID)
}

// Item restituisce la voce e il suo progetto, controllando che l'attore la veda.
func (s *Service) Item(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*engine.Element, string, error) {
	el, err := s.Eng.Get(ctx, tx, actor, ref)
	if err != nil {
		return nil, "", err
	}
	projectID, _, err := core.ItemProject(ctx, tx, el.ID)
	if err != nil {
		return nil, "", err
	}
	return el, projectID, nil
}

// ItemPatch modifica una voce: solo i campi indicati; "" toglie team, applicazione, fornitore,
// fase o assegnatario.
type ItemPatch struct {
	Title         *string  `json:"title"`
	PhaseID       *string  `json:"phase_id"`
	Mode          *string  `json:"delivery_mode"`
	TeamID        *string  `json:"team_id"`
	ApplicationID *string  `json:"application_id"`
	SupplierID    *string  `json:"supplier_id"`
	AssigneeID    *string  `json:"assignee_id"`
	EffortDays    *float64 `json:"estimate_effort_days"`
	Weight        *float64 `json:"weight"` // 0 = torna alla stima
	Contractual   *bool    `json:"contractual"`
	// Clear: i dati da svuotare, per nome; oggi solo la stima (estimate_effort_days). Una stima che manca dalla
	// modifica resta com'è: per toglierla va detto qui.
	Clear []string `json:"clear,omitempty"`
}

// UpdateItem modifica una voce del piano (work package, attività, milestone) con i soli campi presenti nel
// patch. Controlla che chi agisce possa pianificare, valida il patch, alza la versione della voce e scrive
// attività e audit. Restituisce la voce riletta.
func (s *Service) UpdateItem(ctx context.Context, tx pgx.Tx, actor engine.Actor, itemRef string, in ItemPatch) (*ItemView, error) {
	el, projectID, err := s.Item(ctx, tx, actor, itemRef)
	if err != nil {
		return nil, err
	}
	if err := authorizeItemPatch(ctx, tx, actor, projectID, el, in); err != nil {
		return nil, err
	}
	if err := checkItemPatch(ctx, tx, projectID, el, in); err != nil {
		return nil, err
	}
	if err := changeItem(ctx, tx, actor, el, in); err != nil {
		return nil, err
	}
	if err := itemssql.New(tx).BumpVersion(ctx, itemssql.BumpVersionParams{ID: el.ID, UpdatedBy: sqlval.OptionalString(actor.MemberID)}); err != nil {
		return nil, err
	}
	if err := engine.AddActivity(ctx, tx, el.ID, actor.MemberID, "field", "plan_item", in, nil); err != nil {
		return nil, err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "plan.item.update", EntityType: el.TypeKey, EntityID: el.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, in); err != nil {
		return nil, err
	}
	if el.TypeKey == core.TypeWorkPackage && in.ApplicationID != nil {
		if err := s.notifyConflicts(ctx, tx, actor, projectID); err != nil {
			return nil, err
		}
	}
	return s.ItemView(ctx, tx, actor, el.ID)
}

// DeleteItem toglie la voce dal piano (cancellazione logica, con le sue attività). Se la voce è un impegno della baseline
// la chiede a chi firma le variazioni: resta nel piano e la risposta è la chiave della variazione.
func (s *Service) DeleteItem(ctx context.Context, tx pgx.Tx, actor engine.Actor, itemRef string) (string, error) {
	el, projectID, err := s.Item(ctx, tx, actor, itemRef)
	if err != nil {
		return "", err
	}
	if ok, err := canPlanItem(ctx, tx, actor, projectID, el); err != nil || !ok {
		return "", core.FirstErr(err, engine.ErrForbidden)
	}
	// Un work package con SAL dichiarati o deliverable già consegnati non sparisce: fanno prova. Lo si annulla.
	proofs, err := itemssql.New(tx).HasProofs(ctx, &el.ID)
	if err != nil {
		return "", err
	}
	if proofs {
		return "", engine.InvalidCode("validation.projects.item_has_proofs", "item", "%s ha SAL o deliverable già consegnati: non si elimina, si annulla", el.Key)
	}
	commitment := el.TypeKey == core.TypeWorkPackage || el.TypeKey == core.TypeMilestone
	if commitment {
		if key, err := s.AskRemoval(ctx, tx, actor, el, projectID); err != nil || key != "" {
			return key, err
		}
	}
	if err := RemoveItem(ctx, tx, actor, projectID, core.Ref{ID: el.ID, Key: el.Key}, el.TypeKey); err != nil {
		return "", err
	}
	// Una voce della baseline tolta dal piano è uno scostamento di perimetro.
	if commitment {
		return "", s.CheckTolerances(ctx, tx, actor, projectID)
	}
	return "", nil
}

// RemoveItem toglie la voce dal piano, con le sue attività e le sue dipendenze. Se nel frattempo ha SAL o deliverable
// consegnati resta come prova, annullata.
func RemoveItem(ctx context.Context, tx pgx.Tx, actor engine.Actor, projectID string, item core.Ref, typeKey string) error {
	q := itemssql.New(tx)
	proofs, err := q.HasProofs(ctx, &item.ID)
	if err != nil {
		return err
	}
	if proofs {
		err = changesql.New(tx).CancelItem(ctx, item.ID)
	} else {
		err = q.DeleteItem(ctx, itemssql.DeleteItemParams{ID: item.ID, UpdatedBy: sqlval.OptionalString(actor.MemberID)})
	}
	if err != nil {
		return err
	}
	if err := q.DeleteDependencies(ctx, item.ID); err != nil {
		return err
	}
	if err := engine.AddActivity(ctx, tx, projectID, actor.MemberID, "plan", "item_removed", core.ItemActivity{Item: item.Key}, nil); err != nil {
		return err
	}
	return audit.Append(ctx, tx, audit.Event{Action: "plan.item.delete", EntityType: typeKey, EntityID: item.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP})
}

// ItemView è la voce con il suo progetto, per la scheda della voce e le risposte delle API.
type ItemView struct {
	core.Item
	Project   core.Ref `json:"project"`
	Phase     *string  `json:"phase"`
	CanEdit   bool     `json:"can_edit"`
	CanUpdate bool     `json:"can_update"` // avanzamento e date del proprio perimetro
	// CanPlanPart: chi guarda pianifica dentro la parte (attività, milestone, stima) senza pianificare il progetto.
	CanPlanPart bool `json:"can_plan_part"`
	// Awaiting: il work package aspetta che il responsabile lo accetti (waiting_acceptance.go).
	Awaiting *gates.Awaiting `json:"awaiting,omitempty"`
	// OwnEpics: gli id delle epic che hanno il work package come genitore: sono quelle che si possono staccare.
	OwnEpics []string `json:"own_epics"`
	// BusinessPriority: la priorità per il business del work package, letta dall'area toccata da cui nasce (part.go).
	BusinessPriority *int `json:"business_priority"`
}

// ItemView restituisce la voce di piano (ErrNotFound se l'elemento non è una voce di piano).
func (s *Service) ItemView(ctx context.Context, tx pgx.Tx, actor engine.Actor, itemRef string) (*ItemView, error) {
	el, projectID, err := s.Item(ctx, tx, actor, itemRef)
	if err != nil {
		return nil, err
	}
	proj, err := s.Eng.Get(ctx, tx, engine.Actor{Permissions: []string{"element.read"}}, projectID)
	if err != nil {
		return nil, err
	}
	p, err := s.LoadPlan(ctx, tx, proj)
	if err != nil {
		return nil, err
	}
	if err := s.LimitPlan(ctx, tx, actor, p, nil); err != nil {
		return nil, err
	}
	out := &ItemView{Project: core.Ref{ID: proj.ID, Key: proj.Key, Title: proj.Title}}
	for _, it := range p.Items {
		if it.ID == el.ID {
			out.Item = it
		}
	}
	if out.ID == "" {
		return nil, engine.ErrNotFound
	}
	for _, ph := range p.Phases {
		if out.PhaseID != nil && ph.ID == *out.PhaseID {
			name := ph.Name
			out.Phase = &name
		}
	}
	// Sul work package modifica tutto chi pianifica il progetto; attività e milestone anche chi segue la parte.
	if out.CanEdit, err = canPlanItem(ctx, tx, actor, projectID, el); err != nil {
		return nil, err
	}
	if out.CanPlanPart, err = CanPlanPart(ctx, tx, actor, projectID, partOf(el)); err != nil {
		return nil, err
	}
	if out.CanUpdate, err = core.CanUpdateItem(ctx, tx, actor, projectID, el); err != nil {
		return nil, err
	}
	if out.Awaiting, err = s.AwaitingOf(ctx, tx, el, &out.Item); err != nil {
		return nil, err
	}
	if out.OwnEpics, err = ownEpics(ctx, tx, el.ID, out.Epics); err != nil {
		return nil, err
	}
	if el.TypeKey == core.TypeWorkPackage {
		if out.BusinessPriority, err = businessPriority(ctx, tx, el.ID); err != nil {
			return nil, err
		}
	}
	return out, nil
}
