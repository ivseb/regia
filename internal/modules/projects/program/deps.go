package program

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"regia/internal/engine"
	"regia/internal/modules/projects/core"
	"regia/internal/modules/projects/gates"
	"regia/internal/modules/projects/internal/itemssql"
	"regia/internal/modules/projects/plan"
	"regia/internal/platform/audit"
	"regia/internal/platform/calendar"
	"regia/internal/platform/sqlval"
)

// CrossDepInput crea una dipendenza da una milestone di un altro progetto.
type CrossDepInput struct {
	MilestoneID string  `json:"milestone_id"`
	ItemID      *string `json:"item_id"`
	NeedBy      *string `json:"need_by"`
	Note        string  `json:"note"`
}

// crossDepMilestone risolve la milestone di un altro progetto da cui si dipende: deve esistere, essere leggibile e non essere di questo progetto.
func (s *Service) crossDepMilestone(ctx context.Context, tx pgx.Tx, actor engine.Actor, proj *engine.Element, in CrossDepInput) (string, error) {
	mID := plan.ResolveID(ctx, tx, strings.TrimSpace(in.MilestoneID))
	var other *string
	if engine.IsUUID(mID) {
		other, _ = itemssql.New(tx).MilestoneProject(ctx, mID)
	}
	if other == nil || *other == "" {
		return "", engine.NotFound("milestone_id", "milestone", "milestone inesistente")
	}
	if ok, err := s.Eng.CanRead(ctx, tx, actor, mID); err != nil || !ok {
		return "", core.FirstErr(err, engine.NotFound("milestone_id", "milestone", "milestone inesistente"))
	}
	if *other == proj.ID {
		return "", engine.InvalidCode("validation.projects.xdep_same", "milestone_id", "la milestone è di questo progetto: usa le dipendenze del piano")
	}
	return mID, nil
}

// crossDepItem risolve la voce del progetto che dipende dalla milestone (nil se non indicata) e controlla che sia di questo progetto.
func crossDepItem(ctx context.Context, tx pgx.Tx, proj *engine.Element, in CrossDepInput) (*string, error) {
	var itemID *string
	if in.ItemID != nil && strings.TrimSpace(*in.ItemID) != "" {
		id := plan.ResolveID(ctx, tx, strings.TrimSpace(*in.ItemID))
		pid := ""
		if engine.IsUUID(id) {
			pid, _, _ = core.ItemProject(ctx, tx, id)
		}
		if pid != proj.ID {
			return nil, engine.InvalidCode("validation.projects.xdep_item", "item_id", "la voce non è di questo progetto")
		}
		itemID = &id
	}
	return itemID, nil
}

// crossDepNeed legge la data entro cui serve la milestone (nil se non indicata).
func crossDepNeed(in CrossDepInput) (*string, error) {
	var need *string
	if in.NeedBy != nil && strings.TrimSpace(*in.NeedBy) != "" {
		d, err := calendar.Parse(strings.TrimSpace(*in.NeedBy))
		if err != nil {
			return nil, engine.InvalidValue("need_by", "data non valida (AAAA-MM-GG)")
		}
		need = new(d.Format(time.DateOnly))
	}
	return need, nil
}

// CreateCrossDep: il progetto (o una sua voce) dipende da una milestone di un altro progetto.
// Serve poter pianificare il progetto e leggere la milestone.
func (s *Service) CreateCrossDep(ctx context.Context, tx pgx.Tx, actor engine.Actor, projectRef string, in CrossDepInput) (*core.Plan, error) {
	proj, err := s.Project(ctx, tx, actor, projectRef)
	if err != nil {
		return nil, err
	}
	if ok, err := core.CanPlan(ctx, tx, actor, proj.ID); err != nil || !ok {
		return nil, core.FirstErr(err, engine.ErrForbidden)
	}
	mID, err := s.crossDepMilestone(ctx, tx, actor, proj, in)
	if err != nil {
		return nil, err
	}
	itemID, err := crossDepItem(ctx, tx, proj, in)
	if err != nil {
		return nil, err
	}
	need, err := crossDepNeed(in)
	if err != nil {
		return nil, err
	}
	if itemID == nil && need == nil {
		return nil, engine.InvalidCode("validation.projects.xdep_need", "need_by", "indica la data che serve o la voce che dipende")
	}
	note := strings.TrimSpace(in.Note)
	if len(note) > 500 {
		return nil, engine.TooLong("note", 500, "nota troppo lunga (massimo 500 caratteri)")
	}
	id, err := itemssql.New(tx).AddDependency(ctx, itemssql.AddDependencyParams{
		ProjectID: proj.ID, ItemID: itemID, MilestoneID: mID, NeedBy: need, Note: note, CreatedBy: sqlval.OptionalString(actor.MemberID),
	})
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return nil, engine.InvalidCode("validation.projects.xdep_exists", "milestone_id", "la dipendenza c'è già")
	}
	if err != nil {
		return nil, err
	}
	payload := DependencyCreated{Dependency: id, Milestone: mID, Item: itemID, NeedBy: need}
	if err := engine.AddActivity(ctx, tx, proj.ID, actor.MemberID, "plan", "cross_dependency", payload, nil); err != nil {
		return nil, err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "plan.xdep.create", EntityType: core.TypeProject, EntityID: proj.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, payload); err != nil {
		return nil, err
	}
	if err := s.NotifyDeps(ctx, tx, actor, proj.ID); err != nil {
		return nil, err
	}
	return s.GetPlan(ctx, tx, actor, proj.ID)
}

// DeleteCrossDep toglie la dipendenza (chi pianifica il progetto che dipende).
func (s *Service) DeleteCrossDep(ctx context.Context, tx pgx.Tx, actor engine.Actor, projectRef, id string) (*core.Plan, error) {
	proj, err := s.Project(ctx, tx, actor, projectRef)
	if err != nil {
		return nil, err
	}
	if ok, err := core.CanPlan(ctx, tx, actor, proj.ID); err != nil || !ok {
		return nil, core.FirstErr(err, engine.ErrForbidden)
	}
	if !engine.IsUUID(id) {
		return nil, engine.ErrNotFound
	}
	count, err := itemssql.New(tx).DeleteDependency(ctx, itemssql.DeleteDependencyParams{ID: id, ProjectID: proj.ID})
	if err != nil {
		return nil, err
	}
	if count == 0 {
		return nil, engine.ErrNotFound
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "plan.xdep.delete", EntityType: core.TypeProject, EntityID: proj.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, DependencyDeleted{Dependency: id}); err != nil {
		return nil, err
	}
	return s.GetPlan(ctx, tx, actor, proj.ID)
}

// DepCandidate è una milestone di un altro progetto da cui si può dipendere.
type DepCandidate struct {
	Milestone     core.Ref `json:"milestone"`
	Project       core.Ref `json:"project"`
	Date          *string  `json:"date"`
	StateCategory string   `json:"state_category"`
	// SameProgram: il progetto della milestone sta nello stesso programma (si propone per primo).
	SameProgram bool `json:"same_program"`
}

// DepCandidates elenca le milestone aperte degli altri progetti aperti che l'attore legge: prima
// quelle dello stesso programma, poi per data.
func (s *Service) DepCandidates(ctx context.Context, tx pgx.Tx, actor engine.Actor, projectRef string) ([]DepCandidate, error) {
	proj, err := s.Project(ctx, tx, actor, projectRef)
	if err != nil {
		return nil, err
	}
	rows, err := itemssql.New(tx).Candidates(ctx, proj.ID)
	if err != nil {
		return nil, err
	}
	out := []DepCandidate{}
	rd := s.Reader(actor)
	for _, r := range rows {
		c := DepCandidate{
			Milestone: core.Ref{ID: r.MilestoneID, Key: r.MilestoneRef, Title: r.MilestoneTitle},
			Project:   core.Ref{ID: r.ProjectID, Key: r.ProjectRef, Title: r.ProjectTitle},
			Date:      gates.DateStr(r.DueAt), StateCategory: r.StateCategory, SameProgram: r.SameProgram,
		}
		okM, err := rd.Can(ctx, tx, c.Milestone.ID)
		if err != nil {
			return nil, err
		}
		okP, err := rd.Can(ctx, tx, c.Project.ID)
		if err != nil {
			return nil, err
		}
		if okM && okP {
			out = append(out, c)
		}
	}
	return out, nil
}

// NotifyDeps controlla le dipendenze che toccano il progetto (le sue verso altri e quelle degli
// altri sulle sue milestone): quando una milestone va oltre la data che serve avvisa i PM del
// progetto che dipende, una volta per data della milestone; quando rientra dimentica l'avviso.
func (s *Service) NotifyDeps(ctx context.Context, tx pgx.Tx, actor engine.Actor, projectID string) error {
	q := itemssql.New(tx)
	rows, err := q.Dependencies(ctx, itemssql.DependenciesParams{ProjectIds: []string{projectID}})
	if err != nil {
		return err
	}
	now := plan.Today()
	for _, row := range rows {
		d := plan.CrossDependency(row, now)
		if d.LateDays == 0 {
			if d.Alerted != nil {
				if err := q.ClearAlert(ctx, d.ID); err != nil {
					return err
				}
			}
			continue
		}
		mark := d.MilestoneDate
		if mark == nil || plan.Parse(mark).Before(plan.Today()) {
			t := plan.Today().Format(time.DateOnly)
			mark = &t
		}
		// Già segnalata per questa data (o, con la data passata, già segnalata dopo la scadenza).
		if d.Alerted != nil && (*d.Alerted == *mark || d.MilestoneDate == nil || plan.Parse(d.MilestoneDate).Before(plan.Today())) {
			continue
		}
		if err := q.SetAlert(ctx, itemssql.SetAlertParams{ID: d.ID, AlertedEnd: *mark}); err != nil {
			return err
		}
		payload := DependencyLateNotice{Project: d.Project.Key, Other: d.MilestoneOf.Key, Milestone: d.Milestone.Key,
			Need: *d.NeedBy, Date: sqlval.Deref(d.MilestoneDate), Days: d.LateDays}
		if d.Item != nil {
			payload.Item = &d.Item.Key
		}
		if err := s.NotifyPM(ctx, tx, actor, d.ProjectID, d.ProjectID, "dependency_late", &payload); err != nil {
			return err
		}
	}
	return nil
}

// DependencyCreated è il contenuto dell'evento di storia scritto alla creazione di una dipendenza fra progetti.
type DependencyCreated struct {
	Dependency string  `json:"dependency"`
	Milestone  string  `json:"milestone"`
	Item       *string `json:"item"`
	NeedBy     *string `json:"need_by"`
}

// DependencyDeleted è il contenuto dell'evento di storia scritto all'eliminazione di una dipendenza fra progetti.
type DependencyDeleted struct {
	Dependency string `json:"dependency"`
}

// DependencyLateNotice è l'avviso al PM per una dipendenza fra progetti in ritardo.
type DependencyLateNotice struct {
	core.PmNotice
	Project   string  `json:"project"`
	Other     string  `json:"other"`
	Milestone string  `json:"milestone"`
	Need      string  `json:"need"`
	Date      string  `json:"date"`
	Days      int     `json:"days"`
	Item      *string `json:"item,omitempty"`
}
