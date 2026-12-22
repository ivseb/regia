package projects

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"regia/internal/engine"
	"regia/internal/modules/projects/internal/itemssql"
	"regia/internal/platform/audit"
	"regia/internal/platform/calendar"
	"regia/internal/platform/sqlval"
)

// Dipendenze tra progetti: un progetto,
// o una sua voce, ha bisogno di una milestone di un altro progetto entro una data, dentro un
// programma o fuori. La data che serve è quella impostata (need_by) oppure, senza, l'inizio della
// voce che dipende. Se la milestone è prevista oltre quella data, o la data è passata e la
// milestone non è raggiunta, la dipendenza è in ritardo: il progetto che dipende diventa giallo
// («external_late») e i suoi PM ricevono un avviso, una volta per slittamento (alerted_end).
//
// La dipendenza si vede da tutte e due le parti: nel piano del progetto che dipende (External) e
// in quello del progetto della milestone (Dependents). Le parti che l'attore non legge restano
// senza titolo, come nei conflitti.

// CrossDep è una dipendenza tra progetti.
type CrossDep struct {
	ID string `json:"id"`
	// Il progetto che dipende e la sua voce (nil = il progetto intero); nil se non leggibili.
	Project *Ref    `json:"project"`
	ItemID  *string `json:"item_id"`
	Item    *Ref    `json:"item"`
	// La milestone di cui ha bisogno e il suo progetto; nil se non leggibili.
	MilestoneID    string  `json:"milestone_id"`
	Milestone      *Ref    `json:"milestone"`
	MilestoneOf    *Ref    `json:"milestone_project"`
	MilestoneDate  *string `json:"milestone_date"`
	MilestoneBase  *string `json:"milestone_baseline"`
	MilestoneState string  `json:"milestone_state_category"`
	// NeedBy è la data che serve (impostata o, senza, l'inizio della voce); NeedBySet quella impostata.
	NeedBy    *string `json:"need_by"`
	NeedBySet *string `json:"need_by_set"`
	Note      string  `json:"note"`
	// LateDays: di quanti giorni lavorativi la milestone va oltre la data che serve (0 = in tempo).
	LateDays int `json:"late_days"`
	// Restricted: una delle due parti non è leggibile («un altro progetto»).
	Restricted bool `json:"restricted,omitempty"`
	ProjectID  string `json:"-"`
	ProviderID string `json:"-"`
	Alerted    *string `json:"-"`
}

func CrossDependency(r itemssql.DependenciesRow, now time.Time) CrossDep {
	d := CrossDep{
		ID: r.ID, ProjectID: r.ProjectID, ProviderID: r.ProviderID, ItemID: r.ItemID, MilestoneID: r.MilestoneID,
		Project:       &Ref{ID: r.ProjectID, Key: r.ProjectRef, Title: r.ProjectTitle},
		Milestone:     &Ref{ID: r.MilestoneID, Key: r.MilestoneRef, Title: r.MilestoneTitle},
		MilestoneOf:   &Ref{ID: r.ProviderID, Key: r.ProviderRef, Title: r.ProviderTitle},
		MilestoneDate: DateStr(r.DueAt), MilestoneBase: DateStr(r.BaselineDate), MilestoneState: r.MilestoneState,
		NeedBySet: DateStr(r.NeedBy), Alerted: DateStr(r.AlertedEnd), Note: r.Note,
	}
	if r.ItemID != nil && r.ItemRef != nil {
		d.Item = &Ref{ID: *r.ItemID, Key: *r.ItemRef, Title: sqlval.Deref(r.ItemTitle)}
	}
	d.NeedBy = d.NeedBySet
	if d.NeedBy == nil && d.Item != nil {
		d.NeedBy = DateStr(r.StartAt)
	}
	d.LateDays = depLate(d.NeedBy, d.MilestoneDate, d.MilestoneState, now)
	return d
}

// depLate: giorni lavorativi oltre la data che serve. Una milestone raggiunta (o annullata) non è
// in ritardo; una non raggiunta con la data passata vale come prevista oggi.
func depLate(need, date *string, state string, now time.Time) int {
	if need == nil || state == "done" || state == "cancelled" {
		return 0
	}
	n := Parse(need)
	if n == nil {
		return 0
	}
	eff := now
	if d := Parse(date); d != nil && d.After(now) {
		eff = *d
	}
	if !eff.After(*n) {
		return 0
	}
	return calendar.Workdays(n.AddDate(0, 0, 1), eff)
}

// loadDeps mette sul piano le dipendenze verso altri progetti (External) e quelle che altri
// progetti hanno sulle sue milestone (Dependents).
func loadDeps(ctx context.Context, tx pgx.Tx, p *Plan) error {
	p.External, p.Dependents = []CrossDep{}, []CrossDep{}
	rows, err := itemssql.New(tx).Dependencies(ctx, itemssql.DependenciesParams{ProjectID: p.Project.ID, Ordered: true})
	if err != nil {
		return err
	}
	now := Today()
	for _, row := range rows {
		d := CrossDependency(row, now)
		if d.ProjectID == p.Project.ID {
			p.External = append(p.External, d)
		} else {
			p.Dependents = append(p.Dependents, d)
		}
	}
	return nil
}

// limitDeps applica i limiti di visibilità del singolo elemento alle dipendenze.
func limitDeps(ctx context.Context, tx pgx.Tx, r *Reader, ds []CrossDep) error {
	for i := range ds {
		d := &ds[i]
		for _, side := range []struct {
			proj, item **Ref
		}{{&d.Project, &d.Item}, {&d.MilestoneOf, &d.Milestone}} {
			if *side.proj != nil {
				ok, err := r.Can(ctx, tx, (*side.proj).ID)
				if err != nil {
					return err
				}
				if !ok {
					*side.proj, *side.item, d.Restricted = nil, nil, true
					continue
				}
			}
			if *side.item != nil {
				ok, err := r.Can(ctx, tx, (*side.item).ID)
				if err != nil {
					return err
				}
				if !ok {
					*side.item = nil
				}
			}
		}
	}
	return nil
}

// CrossDepInput crea una dipendenza da una milestone di un altro progetto.
type CrossDepInput struct {
	MilestoneID string  `json:"milestone_id"`
	ItemID      *string `json:"item_id"`
	NeedBy      *string `json:"need_by"`
	Note        string  `json:"note"`
}

// crossDepMilestone risolve la milestone di un altro progetto da cui si dipende: deve esistere, essere leggibile e non essere di questo progetto.
func (s *Service) crossDepMilestone(ctx context.Context, tx pgx.Tx, actor engine.Actor, proj *engine.Element, in CrossDepInput) (string, error) {
	mID := ResolveID(ctx, tx, strings.TrimSpace(in.MilestoneID))
	var other *string
	if engine.IsUUID(mID) {
		other, _ = itemssql.New(tx).MilestoneProject(ctx, mID)
	}
	if other == nil || *other == "" {
		return "", engine.NotFound("milestone_id", "milestone", "milestone inesistente")
	}
	if ok, err := s.Eng.CanRead(ctx, tx, actor, mID); err != nil || !ok {
		return "", FirstErr(err, engine.NotFound("milestone_id", "milestone", "milestone inesistente"))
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
		id := ResolveID(ctx, tx, strings.TrimSpace(*in.ItemID))
		pid := ""
		if engine.IsUUID(id) {
			pid, _, _ = ItemProject(ctx, tx, id)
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
func (s *Service) CreateCrossDep(ctx context.Context, tx pgx.Tx, actor engine.Actor, projectRef string, in CrossDepInput) (*Plan, error) {
	proj, err := s.Project(ctx, tx, actor, projectRef)
	if err != nil {
		return nil, err
	}
	if ok, err := CanPlan(ctx, tx, actor, proj.ID); err != nil || !ok {
		return nil, FirstErr(err, engine.ErrForbidden)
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
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "plan.xdep.create", EntityType: TypeProject, EntityID: proj.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, payload); err != nil {
		return nil, err
	}
	if err := s.NotifyDeps(ctx, tx, actor, proj.ID); err != nil {
		return nil, err
	}
	return s.GetPlan(ctx, tx, actor, proj.ID)
}

// DeleteCrossDep toglie la dipendenza (chi pianifica il progetto che dipende).
func (s *Service) DeleteCrossDep(ctx context.Context, tx pgx.Tx, actor engine.Actor, projectRef, id string) (*Plan, error) {
	proj, err := s.Project(ctx, tx, actor, projectRef)
	if err != nil {
		return nil, err
	}
	if ok, err := CanPlan(ctx, tx, actor, proj.ID); err != nil || !ok {
		return nil, FirstErr(err, engine.ErrForbidden)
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
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "plan.xdep.delete", EntityType: TypeProject, EntityID: proj.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, DependencyDeleted{Dependency: id}); err != nil {
		return nil, err
	}
	return s.GetPlan(ctx, tx, actor, proj.ID)
}

// DepCandidate è una milestone di un altro progetto da cui si può dipendere.
type DepCandidate struct {
	Milestone     Ref     `json:"milestone"`
	Project       Ref     `json:"project"`
	Date          *string `json:"date"`
	StateCategory string  `json:"state_category"`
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
			Milestone: Ref{ID: r.MilestoneID, Key: r.MilestoneRef, Title: r.MilestoneTitle},
			Project:   Ref{ID: r.ProjectID, Key: r.ProjectRef, Title: r.ProjectTitle},
			Date:      DateStr(r.DueAt), StateCategory: r.StateCategory, SameProgram: r.SameProgram,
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
	rows, err := q.Dependencies(ctx, itemssql.DependenciesParams{ProjectID: projectID})
	if err != nil {
		return err
	}
	now := Today()
	for _, row := range rows {
		d := CrossDependency(row, now)
		if d.LateDays == 0 {
			if d.Alerted != nil {
				if err := q.ClearAlert(ctx, d.ID); err != nil {
					return err
				}
			}
			continue
		}
		mark := d.MilestoneDate
		if mark == nil || Parse(mark).Before(Today()) {
			t := Today().Format(time.DateOnly)
			mark = &t
		}
		// Già segnalata per questa data (o, con la data passata, già segnalata dopo la scadenza).
		if d.Alerted != nil && (*d.Alerted == *mark || d.MilestoneDate == nil || Parse(d.MilestoneDate).Before(Today())) {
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

type DependencyCreated struct {
	Dependency string  `json:"dependency"`
	Milestone  string  `json:"milestone"`
	Item       *string `json:"item"`
	NeedBy     *string `json:"need_by"`
}
type DependencyDeleted struct {
	Dependency string `json:"dependency"`
}

type DependencyLateNotice struct {
	PmNotice
	Project   string  `json:"project"`
	Other     string  `json:"other"`
	Milestone string  `json:"milestone"`
	Need      string  `json:"need"`
	Date      string  `json:"date"`
	Days      int     `json:"days"`
	Item      *string `json:"item,omitempty"`
}
