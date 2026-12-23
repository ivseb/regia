package epic

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/work/core"
	"regia/internal/modules/work/internal/boardsql"
	"regia/internal/modules/work/teams"
	"regia/internal/platform/audit"
	"regia/internal/platform/sqlval"
)

// Assegnazione ai team (demand.md §8): quando il team accetta il perimetro
// dell'impatto nasce un epic nello spazio del team, figlio dell'impatto (che è figlio della
// richiesta), con la riga di assignments che lega impatto, team ed epic. L'avanzamento
// dell'epic (story chiuse) risale all'impatto e alla richiesta come fatto "avanzamento".

// Progress è l'avanzamento di un insieme di epic.
type Progress struct {
	Done    int     `json:"done"`    // story (figli) chiuse
	Total   int     `json:"total"`   // story non annullate
	Percent float64 `json:"percent"` // 0..100, una cifra decimale
	Epics   int     `json:"epics"`
	Open    int     `json:"open_epics"`
}

// EpicProgress calcola l'avanzamento degli epic indicati: figli chiusi su figli non annullati.
// Un epic senza figli conta come una unità, chiusa se l'epic è chiuso. Gli epic annullati
// non contano.
func EpicProgress(ctx context.Context, tx pgx.Tx, epicIDs []string) (Progress, error) {
	p, err := ProgressOfEach(ctx, tx, map[string][]string{"": epicIDs})
	return p[""], err
}

// ProgressOfEach è l'avanzamento di più insiemi di epic, letti insieme: la chiave la sceglie chi chiama.
func ProgressOfEach(ctx context.Context, tx pgx.Tx, sets map[string][]string) (map[string]Progress, error) {
	var ids []string
	for _, set := range sets {
		ids = append(ids, set...)
	}
	out := make(map[string]Progress, len(sets))
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := boardsql.New(tx).EpicProgressRows(ctx, ids)
	if err != nil {
		return nil, err
	}
	byID := make(map[string]boardsql.EpicProgressRowsRow, len(rows))
	for _, r := range rows {
		byID[r.ID] = r
	}
	for key, set := range sets {
		var p Progress
		counted := map[string]bool{}
		for _, id := range set {
			if r, ok := byID[id]; ok && !counted[id] {
				counted[id] = true
				p.add(r.Category, int(r.Done), int(r.Total))
			}
		}
		if p.Total > 0 {
			p.Percent = math.Round(float64(p.Done)*1000/float64(p.Total)) / 10
		}
		out[key] = p
	}
	return out, nil
}

// add conta un epic: annullato non conta, senza storie vale come una sola.
func (p *Progress) add(category string, done, total int) {
	if category == "cancelled" {
		return
	}
	p.Epics++
	if category != "done" {
		p.Open++
	}
	if total == 0 {
		total = 1
		if category == "done" {
			done = 1
		}
	}
	p.Done += done
	p.Total += total
}

// epicsOf restituisce gli epic figli di un impatto, o degli impatti di una richiesta.
func epicsOf(ctx context.Context, tx pgx.Tx, el *engine.Element) ([]string, error) {
	q := boardsql.New(tx)
	switch el.TypeKey {
	case core.ImpactType:
		return q.ImpactEpics(ctx, el.ID)
	case core.RequestType:
		return q.RequestEpics(ctx, el.ID)
	case core.WorkPackageType:
		return EpicsOfWorkPackage(ctx, tx, el.ID)
	}
	return nil, nil
}

// EpicsOfWorkPackage restituisce gli epic di un work package di un progetto: i figli del
// work package e, se nasce da un impatto, quelli dell'impatto.
func EpicsOfWorkPackage(ctx context.Context, tx pgx.Tx, wpID string) ([]string, error) {
	epics, err := EpicsOfWorkPackages(ctx, tx, []string{wpID})
	for _, ids := range epics {
		return ids, err
	}
	return nil, err
}

// EpicsOfWorkPackages restituisce gli epic di ogni work package dell'elenco; chi non ne ha manca.
func EpicsOfWorkPackages(ctx context.Context, tx pgx.Tx, wpIDs []string) (map[string][]string, error) {
	out := map[string][]string{}
	if len(wpIDs) == 0 {
		return out, nil
	}
	rows, err := boardsql.New(tx).WorkPackageEpics(ctx, wpIDs)
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		out[r.WorkPackageID] = append(out[r.WorkPackageID], r.EpicID)
	}
	return out, nil
}

// ProgressOf è l'avanzamento degli epic indicati (story chiuse su story non annullate):
// lo usa il modulo dei progetti per l'avanzamento dei work package agili.
func ProgressOf(ctx context.Context, tx pgx.Tx, epicIDs []string) (Progress, error) {
	return EpicProgress(ctx, tx, epicIDs)
}

// DeliveryFacts: avanzamento degli epic dei team, sull'impatto e sulla richiesta. Senza epic
// i fatti mancano ("avanzamento: assente"): un gate può chiedere "avanzamento: 100".
func (s *Service) DeliveryFacts(ctx context.Context, tx pgx.Tx, el *engine.Element, f engine.Facts) error {
	ids, err := epicsOf(ctx, tx, el)
	if err != nil || len(ids) == 0 {
		return err
	}
	p, err := EpicProgress(ctx, tx, ids)
	if err != nil {
		return err
	}
	keys, err := boardsql.New(tx).EpicKeys(ctx, ids)
	if err != nil {
		return err
	}
	vals := make([]any, len(keys))
	for i, k := range keys {
		vals[i] = k
	}
	f.Set("epic", vals...)
	f.Set("progress", p.Percent)
	f.Set("open_epics", p.Open)
	return nil
}

// ---------------------------------------------------------------------------
// Azione create_epic

// ActionCreateEpic è l'azione del processo che crea l'epic nello spazio del team da un impatto o da una richiesta.
func (s *Service) ActionCreateEpic(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, _ engine.Action) (string, error) {
	switch el.TypeKey {
	case core.ImpactType:
		ep, created, err := s.ensureEpic(ctx, tx, actor, el.ID)
		if err != nil {
			var ve *engine.ValidationError
			if errors.As(err, &ve) {
				return "epic non creato: " + ve.Msg, nil // resta nella storia, il passaggio non si blocca
			}
			return "", err
		}
		if !created {
			return "", engine.ErrNoEffect
		}
		return "epic " + ep.Key + " nello spazio " + ep.SpaceKey, nil
	case core.RequestType:
		impacts, err := boardsql.New(tx).RequestImpactsWithTeam(ctx, el.ID)
		if err != nil {
			return "", err
		}
		var made, skipped []string
		for _, id := range impacts {
			ep, created, err := s.ensureEpic(ctx, tx, actor, id)
			var ve *engine.ValidationError
			if errors.As(err, &ve) {
				skipped = append(skipped, ve.Msg)
				continue
			}
			if err != nil {
				return "", err
			}
			if created {
				made = append(made, ep.Key)
			}
		}
		if len(made) == 0 && len(skipped) == 0 {
			return "", engine.ErrNoEffect
		}
		note := ""
		if len(made) > 0 {
			note = "epic creati: " + strings.Join(made, ", ")
		}
		if len(skipped) > 0 {
			if note != "" {
				note += "; "
			}
			note += "non creati: " + strings.Join(skipped, "; ")
		}
		return note, nil
	case core.WorkPackageType:
		ep, created, err := s.ensureEpicWP(ctx, tx, actor, el.ID)
		if err != nil {
			var ve *engine.ValidationError
			if errors.As(err, &ve) {
				return "epic non creato: " + ve.Msg, nil
			}
			return "", err
		}
		if !created {
			return "", engine.ErrNoEffect
		}
		return "epic " + ep.Key + " nello spazio " + ep.SpaceKey, nil
	default:
		return "azione create_epic valida solo su impatti, richieste e work package", nil
	}
}

// CreateEpicFor crea (se manca) l'epic di un impatto: per i processi senza la regola o per
// gli impatti accettati prima del work management. Serve il referente del team sull'impatto,
// un ruolo di analisi o element.write.
func (s *Service) CreateEpicFor(ctx context.Context, tx pgx.Tx, actor engine.Actor, impactRef string) (*engine.Element, error) {
	imp, err := s.Eng.Get(ctx, tx, actor, impactRef)
	if err != nil {
		return nil, err
	}
	if imp.TypeKey != core.ImpactType && imp.TypeKey != core.WorkPackageType {
		return nil, engine.InvalidCode("validation.work.epic_from_impact", "impact", "l'epic si crea da un impatto")
	}
	if !engine.WritesOn(actor, imp.UnitID, imp.SharedWrite) {
		ok, err := engine.HasRole(ctx, tx, imp.ID, actor.MemberID, []string{"team_lead", "technical_analyst", "demand_manager", "pmo", "project_manager"})
		if err != nil || !ok {
			return nil, core.FirstErr(err, engine.ErrForbidden)
		}
	}
	var ep *engine.Element
	var created bool
	if imp.TypeKey == core.WorkPackageType {
		ep, created, err = s.ensureEpicWP(ctx, tx, actor, imp.ID)
	} else {
		ep, created, err = s.ensureEpic(ctx, tx, actor, imp.ID)
	}
	if err != nil {
		return nil, err
	}
	if created {
		if err := engine.AddActivity(ctx, tx, imp.ID, actor.MemberID, "work", "epic", core.EpicRefDTO{Epic: ep.Key}, nil); err != nil {
			return nil, err
		}
	}
	return ep, nil
}

// ensureEpic crea l'epic dell'impatto nello spazio del team owner (creando lo spazio se
// manca) e l'assegnazione al team. Se c'è già, lo restituisce con created = false.
func (s *Service) ensureEpic(ctx context.Context, tx pgx.Tx, actor engine.Actor, impactID string) (*engine.Element, bool, error) {
	sys := engine.Actor{MemberID: actor.MemberID, AccountID: actor.AccountID, IP: actor.IP, Permissions: []string{"element.read"}}
	q := boardsql.New(tx)
	src, err := q.ImpactEpicSource(ctx, impactID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, false, engine.NotFound("impact", "", "impatto inesistente")
	}
	if err != nil {
		return nil, false, err
	}
	teamID := src.TeamID
	if teamID == nil {
		return nil, false, engine.InvalidCode("validation.work.impact_no_team", "team", "l'impatto non ha un team owner")
	}
	// Già creato? (assegnazione attiva con l'epic, oppure un epic figlio dell'impatto)
	existing, err := q.ExistingEpic(ctx, boardsql.ExistingEpicParams{ElementID: impactID, TeamID: *teamID})
	if err != nil {
		return nil, false, err
	}
	if existing != nil {
		ep, err := s.Eng.Get(ctx, tx, sys, *existing)
		return ep, false, err
	}
	spaceID, err := teams.EnsureTeamSpace(ctx, tx, actor, teams.SpaceInput{TeamID: *teamID})
	if err != nil {
		return nil, false, err
	}
	spaceKey, err := q.SpaceKeyOf(ctx, spaceID)
	if err != nil {
		return nil, false, err
	}
	epTitle, body := impactEpicText(src)
	ep, err := s.Eng.Create(ctx, tx, actor, engine.CreateInput{SpaceKey: spaceKey, TypeKey: core.TypeEpic, Title: epTitle,
		BodyText: body, AssigneeID: sqlval.Deref(src.Lead), ParentID: impactID})
	if err != nil {
		return nil, false, err
	}
	if err := core.FillRanksIn(ctx, tx, spaceID); err != nil {
		return nil, false, err
	}
	if err := q.AcceptImpactAssignment(ctx, boardsql.AcceptImpactAssignmentParams{ElementID: impactID, TeamID: *teamID, ScopeNote: src.TechnicalNote,
		EffortDays: src.EstimateEffortDays, CostCents: src.EstimateCostCents, EpicID: ep.ID, RespondedBy: sqlval.OptionalString(actor.MemberID)}); err != nil {
		return nil, false, err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "assignment.accept", EntityType: "assignment", EntityID: impactID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP},
		core.AssignmentAcceptDTO{TeamID: *teamID, EpicID: ep.ID}); err != nil {
		return nil, false, err
	}
	return ep, true, nil
}

// impactEpicText compone titolo e testo dell'epic che nasce dall'impatto.
func impactEpicText(src boardsql.ImpactEpicSourceRow) (title, body string) {
	body = fmt.Sprintf("Perimetro del team %s sulla richiesta %s «%s», applicazione %s.", sqlval.Deref(src.Team), src.RequestKey, src.RequestTitle, src.Application)
	if strings.TrimSpace(src.TechnicalNote) != "" {
		body += "\n\n" + src.TechnicalNote
	}
	if src.EstimateEffortDays != nil {
		body += fmt.Sprintf("\n\nStima dell'analisi: %s giornate.", trimDays(*src.EstimateEffortDays))
	}
	return capTitle(src.RequestTitle + " · " + src.Application), body
}

// trimDays scrive le giornate con al più un decimale, senza zero finale.
func trimDays(d float64) string {
	return strings.TrimSuffix(strings.TrimSuffix(fmt.Sprintf("%.1f", d), "0"), ".")
}

// capTitle taglia il titolo dell'epic a 500 byte.
func capTitle(t string) string {
	if len(t) > 500 {
		return t[:500]
	}
	return t
}

// ensureEpicWP crea l'epic di un work package agile di un progetto, come per gli impatti: nello
// spazio del team responsabile (creandolo se manca), figlio del work package, con
// l'assegnazione al team. Un work package nato da un impatto usa l'epic dell'impatto.
func (s *Service) ensureEpicWP(ctx context.Context, tx pgx.Tx, actor engine.Actor, wpID string) (*engine.Element, bool, error) {
	sys := engine.Actor{MemberID: actor.MemberID, AccountID: actor.AccountID, IP: actor.IP, Permissions: []string{"element.read"}}
	q := boardsql.New(tx)
	src, err := q.WorkPackageEpicSource(ctx, wpID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, false, engine.NotFound("work_package", "", "work package inesistente")
	}
	if err != nil {
		return nil, false, err
	}
	if src.DeliveryMode != "agile" {
		return nil, false, engine.InvalidCode("validation.work.epic_agile_only", "delivery_mode", "l'epic serve solo ai work package agili")
	}
	if src.ImpactID != nil {
		return s.ensureEpic(ctx, tx, actor, *src.ImpactID)
	}
	teamID := src.TeamID
	if teamID == nil {
		return nil, false, engine.InvalidCode("validation.work.wp_no_team", "team", "il work package non ha un team responsabile")
	}
	existing, err := q.ExistingEpic(ctx, boardsql.ExistingEpicParams{ElementID: wpID, TeamID: *teamID})
	if err != nil {
		return nil, false, err
	}
	if existing != nil {
		ep, err := s.Eng.Get(ctx, tx, sys, *existing)
		return ep, false, err
	}
	spaceID, err := teams.EnsureTeamSpace(ctx, tx, actor, teams.SpaceInput{TeamID: *teamID})
	if err != nil {
		return nil, false, err
	}
	spaceKey, err := q.SpaceKeyOf(ctx, spaceID)
	if err != nil {
		return nil, false, err
	}
	epTitle, body := workPackageEpicText(src)
	ep, err := s.Eng.Create(ctx, tx, actor, engine.CreateInput{SpaceKey: spaceKey, TypeKey: core.TypeEpic, Title: epTitle,
		BodyText: body, AssigneeID: sqlval.Deref(src.Lead), ParentID: wpID})
	if err != nil {
		return nil, false, err
	}
	if err := core.FillRanksIn(ctx, tx, spaceID); err != nil {
		return nil, false, err
	}
	if err := q.AcceptWorkPackageAssignment(ctx, boardsql.AcceptWorkPackageAssignmentParams{ElementID: wpID, TeamID: *teamID,
		EffortDays: src.EstimateEffortDays, EpicID: ep.ID, RespondedBy: sqlval.OptionalString(actor.MemberID)}); err != nil {
		return nil, false, err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "assignment.accept", EntityType: "assignment", EntityID: wpID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP},
		core.AssignmentAcceptDTO{TeamID: *teamID, EpicID: ep.ID, WorkPackage: true}); err != nil {
		return nil, false, err
	}
	return ep, true, nil
}

// workPackageEpicText compone titolo e testo dell'epic che nasce dal work package.
func workPackageEpicText(src boardsql.WorkPackageEpicSourceRow) (title, body string) {
	body = fmt.Sprintf("Work package «%s» del progetto %s «%s», team %s.", src.Title, src.ProjectKey, src.ProjectTitle, sqlval.Deref(src.Team))
	if src.Application != nil {
		body += " Applicazione: " + *src.Application + "."
	}
	if src.EstimateEffortDays != nil {
		body += fmt.Sprintf("\n\nStima del piano: %s giornate.", trimDays(*src.EstimateEffortDays))
	}
	return capTitle(src.ProjectTitle + " · " + src.Title), body
}

// AfterTransition tiene allineato lo stato dell'assegnazione con quello dell'epic.
func (s *Service) AfterTransition(ctx context.Context, tx pgx.Tx, ev engine.TransitionEvent) error {
	if ev.Element.TypeKey != core.TypeEpic {
		return nil
	}
	status := map[string]string{"todo": "accepted", "in_progress": "active", "done": "done", "cancelled": "cancelled"}[ev.Element.StateCategory]
	if status == "" {
		return nil
	}
	return boardsql.New(tx).SyncAssignmentStatus(ctx, boardsql.SyncAssignmentStatusParams{EpicID: &ev.Element.ID, Status: status})
}

// ---------------------------------------------------------------------------
// Vista per il dettaglio

// EpicView è un epic di un team con il suo avanzamento.
type EpicView struct {
	ID            string   `json:"id"`
	Key           string   `json:"key"`
	Title         string   `json:"title"`
	State         string   `json:"state"`
	StateCategory string   `json:"state_category"`
	SpaceKey      string   `json:"space_key"`
	Team          *string  `json:"team"`
	ImpactKey     *string  `json:"impact_key"`
	Application   *string  `json:"application"`
	Assignee      *string  `json:"assignee"`
	Progress      Progress `json:"progress"`
}

// Delivery è ciò che il dettaglio di un elemento mostra del lavoro dei team.
type Delivery struct {
	Kind     string     `json:"kind"` // request | impact | epic | item | sprint | none
	Epics    []EpicView `json:"epics"`
	Progress *Progress  `json:"progress,omitempty"`
	// CanCreateEpic: impatto accettato senza epic, e l'attore può crearlo.
	CanCreateEpic bool     `json:"can_create_epic"`
	Sprint        *Ref     `json:"sprint,omitempty"`
	Space         *Ref     `json:"space,omitempty"`
	Points        *float64 `json:"points,omitempty"`
	// Parent e ParentTypes: a chi appartiene un elemento di lavoro e di che tipo può essere (chiavi dei tipi).
	Parent      *Ref     `json:"parent,omitempty"`
	ParentTypes []string `json:"parent_types,omitempty"`
}

// Ref è un riferimento leggibile.
type Ref struct {
	Key   string `json:"key"`
	Title string `json:"title"`
	State string `json:"state,omitempty"`
}

// DeliveryOf restituisce epic e avanzamento per richiesta e impatto, avanzamento per l'epic,
// sprint per story, task e bug.
func (s *Service) DeliveryOf(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*Delivery, error) {
	el, err := s.Eng.Get(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	out := &Delivery{Kind: "none", Epics: []EpicView{}}
	q := boardsql.New(tx)
	switch el.TypeKey {
	case core.RequestType, core.ImpactType, core.WorkPackageType:
		out.Kind = map[string]string{core.RequestType: "request", core.ImpactType: "impact", core.WorkPackageType: "work_package"}[el.TypeKey]
		err = s.deliveryDemand(ctx, tx, actor, el, out)
	case core.TypeEpic:
		out.Kind = "epic"
		err = deliveryEpic(ctx, tx, el, out)
	case core.TypeSprint:
		out.Kind = "sprint"
	default:
		err = deliveryItem(ctx, tx, q, el, out)
	}
	if err != nil {
		return nil, err
	}
	if out.Kind != "none" && out.Kind != "request" && out.Kind != "impact" && out.Kind != "work_package" {
		out.Space = &Ref{Key: el.SpaceKey}
		out.Space.Title, _ = q.SpaceNameOf(ctx, el.SpaceID)
	}
	return out, nil
}

// deliveryDemand compila epic, avanzamento e possibilità di creare l'epic per richiesta, impatto e work package.
func (s *Service) deliveryDemand(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, out *Delivery) error {
	ids, err := epicsOf(ctx, tx, el)
	if err != nil {
		return err
	}
	if out.Epics, err = epicViews(ctx, tx, ids); err != nil {
		return err
	}
	if len(ids) > 0 {
		p, err := EpicProgress(ctx, tx, ids)
		if err != nil {
			return err
		}
		out.Progress = &p
	}
	agileWP := false
	if el.TypeKey == core.WorkPackageType {
		if agileWP, err = boardsql.New(tx).IsAgileTeamWorkPackage(ctx, el.ID); err != nil {
			return err
		}
	}
	if (el.TypeKey == core.ImpactType || agileWP) && len(ids) == 0 && (el.StateCategory == "in_progress" || el.StateCategory == "done") {
		if engine.WritesOn(actor, el.UnitID, el.SharedWrite) {
			out.CanCreateEpic = true
		} else if ok, err := engine.HasRole(ctx, tx, el.ID, actor.MemberID, []string{"team_lead", "technical_analyst", "demand_manager", "pmo", "project_manager"}); err != nil {
			return err
		} else {
			out.CanCreateEpic = ok
		}
	}
	return nil
}

// deliveryEpic compila la vista e l'avanzamento dell'epic stessa.
func deliveryEpic(ctx context.Context, tx pgx.Tx, el *engine.Element, out *Delivery) error {
	var err error
	if out.Epics, err = epicViews(ctx, tx, []string{el.ID}); err != nil {
		return err
	}
	p, err := EpicProgress(ctx, tx, []string{el.ID})
	if err != nil {
		return err
	}
	out.Progress = &p
	return nil
}

// deliveryItem compila genitore e sprint di un elemento di lavoro; gli altri tipi restano «none».
func deliveryItem(ctx context.Context, tx pgx.Tx, q *boardsql.Queries, el *engine.Element, out *Delivery) error {
	if ok, err := core.MatchesTypes(ctx, tx, el.TypeID, el.TypeKey, []string{core.AnyItem}); err != nil {
		return err
	} else if !ok {
		return nil
	}
	out.Kind = "item"
	out.ParentTypes = core.ParentTypesOf(el.TypeKey)
	if el.ParentID != nil {
		pr, err := q.ItemParentRef(ctx, *el.ParentID)
		if err == nil {
			out.Parent = &Ref{Key: pr.Ref, Title: pr.Title, State: pr.State}
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
	}
	sp, err := q.ItemSprintRef(ctx, el.ID)
	if err == nil {
		out.Sprint = &Ref{Key: sp.Ref, Title: sp.Title, State: sp.State}
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	return nil
}

func epicViews(ctx context.Context, tx pgx.Tx, ids []string) ([]EpicView, error) {
	if len(ids) == 0 {
		return []EpicView{}, nil
	}
	rows, err := boardsql.New(tx).EpicViews(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make([]EpicView, len(rows))
	for i, r := range rows {
		out[i] = EpicView{ID: r.ID, Key: r.Ref, Title: r.Title, State: r.State, StateCategory: r.StateCategory, SpaceKey: r.SpaceKey,
			Team: r.Team, ImpactKey: r.ImpactKey, Application: r.Application, Assignee: r.Assignee}
	}
	for i := range out {
		if out[i].Progress, err = EpicProgress(ctx, tx, []string{out[i].ID}); err != nil {
			return nil, err
		}
	}
	return out, nil
}
