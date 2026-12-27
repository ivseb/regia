package plan

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/notify"
	"regia/internal/modules/projects/core"
	"regia/internal/modules/projects/internal/changesql"
	"regia/internal/platform/audit"
	"regia/internal/platform/calendar"
	"regia/internal/platform/sqlval"
)

// phaseTpl è una fase di partenza di un modello di progetto.
type phaseTpl struct {
	name string
	gate bool
	// build: la fase in cui vanno i work package nati dagli impatti della richiesta.
	build bool
	// when: solo per i progetti che la soddisfano (conditional_stages.go); vuota = sempre.
	when string
}

// templatePhases: fasi di partenza per modello (projects.md §8: cancelli spenti nel modello
// agile e misto, accesi nel modello a cascata). Il modello crea solo le fasi: i testi che lo
// descrivono (progetti.new.hint.* in web/src/i18n/{it,en}/projects-pm.ts) le elencano tutte,
// quindi cambiando le fasi qui vanno aggiornati anche loro.
var templatePhases = map[string][]phaseTpl{
	"agile":     {{name: "Realizzazione", build: true}, {name: "Rilascio"}},
	"mixed":     {{name: "Analisi"}, {name: "Realizzazione", build: true}, {name: "Collaudo"}, {name: "Rilascio"}},
	"waterfall": {{name: "Analisi", gate: true}, {name: "Disegno", gate: true}, {name: "Sviluppo", gate: true, build: true}, {name: "Test", gate: true}, {name: "Collaudo", gate: true}, {name: "Rilascio"}},
	"contract":  {{name: "Gara"}, {name: "Esecuzione", build: true}, {name: "Accettazione"}},
}

// ProjectInput crea un progetto da zero.
type ProjectInput struct {
	Title    string `json:"title"`
	BodyText string `json:"body_text"`
	Template string `json:"template"` // vuoto = il predefinito del tenant
	Start    string `json:"start"`    // AAAA-MM-GG, facoltativo
	End      string `json:"end"`
	// Deadline: la scadenza del progetto, AAAA-MM-GG, facoltativa. Senza, vale quella delle
	// richieste collegate.
	Deadline  string `json:"deadline"`
	ProgramID string `json:"program_id"`
	// NoPhases: nessuna fase di partenza (per esempio il progetto di una persona sola).
	NoPhases bool `json:"no_phases"`
	// ManagerID: il project manager scelto alla creazione; vuoto = chi crea.
	ManagerID string `json:"manager_id"`
	// UnitID: l'unità che ne risponde, facoltativa; un progetto nato da una richiesta prende la sua.
	UnitID string `json:"unit_id"`
	// Solo per i progetti nati da una richiesta riservata. Non impostabile via API.
	confidentialParent string
}

// CreateProject crea un progetto da zero: obblighi, manutenzioni, progetti imposti dall'alto, home lab.
func (s *Service) CreateProject(ctx context.Context, tx pgx.Tx, actor engine.Actor, in ProjectInput) (*engine.Element, error) {
	if !actor.Has("element.write") && !actor.Has(core.PermPlan) {
		return nil, engine.ErrForbidden
	}
	el, err := s.createProject(ctx, tx, actor, in)
	if err != nil {
		return nil, err
	}
	// Il PM è quello scelto; senza scelta, chi crea il progetto, finché non lo cambia.
	pm := in.ManagerID
	if pm == "" {
		pm = actor.MemberID
	}
	if pm != "" {
		if err := engine.SetStakeholder(ctx, tx, actor, el.ID, "project_manager", pm, "", false); err != nil {
			return nil, err
		}
	}
	el, err = s.Eng.StartProcess(ctx, tx, actor, el)
	if err != nil {
		return nil, err
	}
	if s.AfterCreate != nil {
		if err := s.AfterCreate(ctx, tx, actor, el); err != nil {
			return nil, err
		}
	}
	return el, nil
}

// projectDates legge le date di inizio, fine e scadenza del progetto e le controlla (fine non prima dell'inizio).
func projectDates(in ProjectInput) (start, end, deadline *time.Time, err error) {
	if in.Start != "" || in.End != "" {
		a, err1 := calendar.Parse(in.Start)
		b, err2 := calendar.Parse(in.End)
		if err1 != nil || err2 != nil || b.Before(a) {
			return nil, nil, nil, engine.DateInvalid("start", "date non valide (AAAA-MM-GG, fine dopo l'inizio)")
		}
		start, end = &a, &b
	}
	if in.Deadline != "" {
		d, err := calendar.Parse(in.Deadline)
		if err != nil {
			return nil, nil, nil, engine.DateInvalid("deadline", "data non valida, formato AAAA-MM-GG")
		}
		deadline = &d
	}
	return start, end, deadline, nil
}

// addTemplatePhases crea le fasi del progetto dal modello indicato, nell'ordine del modello.
func addTemplatePhases(ctx context.Context, tx pgx.Tx, q *changesql.Queries, projectID, template string) error {
	phs, err := phasesFor(ctx, tx, template)
	if err != nil {
		return err
	}
	for i, ph := range phs {
		if err := q.AddPhase(ctx, changesql.AddPhaseParams{ProjectID: projectID, Name: ph.name,
			Ordinal: int32(i), GateEnabled: ph.gate}); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) createProject(ctx context.Context, tx pgx.Tx, actor engine.Actor, in ProjectInput) (*engine.Element, error) {
	st, err := s.GetSettings(ctx, tx)
	if err != nil {
		return nil, err
	}
	if in.Template == "" {
		in.Template = st.DefaultTemplate
	}
	if ok, err := core.ValidTemplate(ctx, tx, in.Template); err != nil {
		return nil, err
	} else if !ok {
		return nil, engine.InvalidCode("validation.projects.template", "template", "modello non ammesso (agile, waterfall, mixed, contract o un modello dell'organizzazione)")
	}
	start, end, deadline, err := projectDates(in)
	if err != nil {
		return nil, err
	}
	q := changesql.New(tx)
	if in.ProgramID != "" {
		ok, err := q.HasProgram(ctx, changesql.HasProgramParams{ProgramID: in.ProgramID, TypeKey: core.TypeProgram})
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, engine.NotFound("program_id", "program", "programma inesistente")
		}
	}
	el, err := s.Eng.Create(ctx, tx, actor, engine.CreateInput{SpaceKey: core.SpaceKey, TypeKey: core.TypeProject, Title: in.Title,
		BodyText: in.BodyText, ParentID: in.confidentialParent, UnitID: in.UnitID, DeferStart: true})
	if err != nil {
		return nil, err
	}
	if err := q.AddProject(ctx, changesql.AddProjectParams{ElementID: el.ID, Template: in.Template,
		ProgramID: sqlval.OptionalString(in.ProgramID), Deadline: deadline}); err != nil {
		return nil, err
	}
	if start != nil {
		if err := q.SetDates(ctx, changesql.SetDatesParams{ID: el.ID, StartAt: start, DueAt: end}); err != nil {
			return nil, err
		}
	}
	if !in.NoPhases {
		if err := addTemplatePhases(ctx, tx, q, el.ID, in.Template); err != nil {
			return nil, err
		}
	}
	payload := struct {
		Template string `json:"template"`
		Deadline string `json:"deadline"`
	}{Template: in.Template, Deadline: in.Deadline}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "project.create", EntityType: core.TypeProject, EntityID: el.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, payload); err != nil {
		return nil, err
	}
	return el, nil
}

// RequestApproved: la richiesta ha un'approvazione dello stage-gate concessa, oppure è su una
// fase del percorso principale che viene dopo l'esito «approvato» della sua politica.
func RequestApproved(ctx context.Context, tx pgx.Tx, req *engine.Element) (bool, error) {
	if req.StateCategory == "cancelled" {
		return false, nil
	}
	state, err := changesql.New(tx).ApprovalState(ctx, changesql.ApprovalStateParams{ElementID: &req.ID, TypeID: &req.TypeID})
	if err != nil {
		return false, err
	}
	if state.Approved {
		return true, nil
	}
	t, err := engine.LoadType(ctx, tx, req.TypeKey)
	if err != nil {
		return false, err
	}
	// La fase dell'esito «approvato» della politica; senza, quella col significato «approvata». Più politiche
	// (quella di un processo vecchio e quella del nuovo) hanno esiti diversi: vale il primo che è una fase del
	// processo corrente del tipo.
	target := "Pianificazione"
	if st, found := engine.StateByMeaning(t.States, engine.MeaningApproved); found {
		target = st.Name
	}
	for _, a := range state.ApproveStates {
		if a != "" && slices.ContainsFunc(t.States, func(st engine.State) bool { return strings.EqualFold(st.Name, a) }) {
			target = a
			break
		}
	}
	at, cur := -1, -1
	for i, st := range t.States {
		if st.OffPath {
			continue
		}
		if strings.EqualFold(st.Name, target) {
			at = i
		}
		if strings.EqualFold(st.Name, req.State) {
			cur = i
		}
	}
	return at >= 0 && cur >= at, nil
}

// FromRequest fa della richiesta approvata il suo progetto (o la aggiunge a un progetto
// esistente, se projectRef è indicato): dati, ruoli ereditati, date, fasi del modello e gli
// impatti come work package agili. Se la richiesta ha già un progetto lo restituisce.
func (s *Service) FromRequest(ctx context.Context, tx pgx.Tx, actor engine.Actor, requestRef, projectRef string) (*engine.Element, bool, error) {
	return s.fromRequestAs(ctx, tx, actor, requestRef, projectRef, RequestRoles{})
}

func (s *Service) fromRequestAs(ctx context.Context, tx pgx.Tx, actor engine.Actor, requestRef, projectRef string, roles RequestRoles) (*engine.Element, bool, error) {
	req, err := s.Eng.Get(ctx, tx, actor, requestRef)
	if err != nil {
		return nil, false, err
	}
	if req.TypeKey != core.RequestType {
		return nil, false, engine.ErrNotFound
	}
	if ok, err := CanCreateFromRequest(ctx, tx, actor, req); err != nil || !ok {
		return nil, false, core.FirstErr(err, engine.ErrForbidden)
	}
	targetID := ""
	if projectRef != "" {
		p, err := s.Project(ctx, tx, actor, projectRef)
		if err != nil {
			return nil, false, err
		}
		if ok, err := core.CanPlan(ctx, tx, actor, p.ID); err != nil || !ok {
			return nil, false, core.FirstErr(err, engine.ErrForbidden)
		}
		if err := CheckTransferScope(ctx, tx, req.ID, p.ID); err != nil {
			return nil, false, err
		}
		targetID = p.ID
	}
	proj, created, err := s.provisionFromRequest(ctx, tx, core.SysActor(actor), req, targetID, roles)
	if err == nil && !created {
		// Un progetto che c'era già si restituisce solo a chi lo può leggere.
		proj, err = s.Eng.Get(ctx, tx, actor, proj.ID)
	}
	return proj, created, err
}

// RequestRoles sono i ruoli che chi crea il progetto dalla richiesta sceglie nel modulo «Crea il
// progetto»: il PM e, se la richiesta non lo ha, il referente di business. Per un progetto aggiuntivo anche la
// chiave, scelta da chi chiede e ripetuta a ogni nuovo tentativo, e il titolo (senza, quello della richiesta).
type RequestRoles struct {
	ManagerID       string `json:"manager_id"`
	BusinessOwnerID string `json:"business_owner_id"`
	AdditionalKey   string `json:"additional_project_key"`
	Title           string `json:"title"`
}

// FromRequestWithRoles crea il progetto dalla richiesta approvata come FromRequest e poi assegna i
// ruoli scelti. Il PM è quello scelto; senza scelta resta quello ereditato dalla richiesta o, se la
// richiesta non lo ha, diventa chi crea il progetto. Il referente di business si eredita se c'è;
// altrimenti vale quello scelto (facoltativo). Se il progetto c'era già, i ruoli non si toccano.
func (s *Service) FromRequestWithRoles(ctx context.Context, tx pgx.Tx, actor engine.Actor, requestRef string, roles RequestRoles) (*engine.Element, bool, error) {
	if err := roles.normalizeAdditional(); err != nil {
		return nil, false, err
	}
	proj, created, err := s.fromRequestAs(ctx, tx, actor, requestRef, "", roles)
	if err != nil || !created {
		return proj, created, err
	}
	// Chi ha potuto creare il progetto ne sceglie i ruoli: il controllo l'ha fatto FromRequest.
	sys := core.SysActor(actor)
	pm := roles.ManagerID
	if pm == "" {
		has, err := hasAnyHolder(ctx, tx, proj.ID, "project_manager")
		if err != nil {
			return nil, false, err
		}
		if !has {
			pm = actor.MemberID
		}
	}
	if pm != "" {
		same, err := engine.HasRole(ctx, tx, proj.ID, pm, []string{"project_manager"})
		if err != nil {
			return nil, false, err
		}
		if !same {
			if proj, err = core.AssignManager(ctx, tx, sys, proj, pm); err != nil {
				return nil, false, err
			}
		}
	}
	if roles.BusinessOwnerID != "" {
		has, err := hasAnyHolder(ctx, tx, proj.ID, "business_owner")
		if err != nil {
			return nil, false, err
		}
		if !has {
			if err := engine.SetStakeholder(ctx, tx, sys, proj.ID, "business_owner", roles.BusinessOwnerID, "", true); err != nil {
				return nil, false, err
			}
		}
	}
	return proj, true, nil
}

// CheckTransferScope impedisce che una richiesta riservata porti testi e
// incarichi in un progetto con altri lettori. Anche due radici riservate
// distinte possono avere lettori diversi oggi o dopo una revoca.
func CheckTransferScope(ctx context.Context, tx pgx.Tx, requestID, projectID string) error {
	compatible, err := changesql.New(tx).TransferAllowed(ctx, changesql.TransferAllowedParams{RequestID: requestID, ProjectID: projectID})
	if err != nil {
		return err
	}
	if !compatible {
		return engine.InvalidCode("validation.projects.confidential_target", "project", "Il progetto non eredita la riservatezza della richiesta. Verifica gli accessi prima del trasferimento.")
	}
	return nil
}

// hasAnyHolder dice se qualcuno (persona o gruppo) ha il ruolo sull'elemento.
func hasAnyHolder(ctx context.Context, tx pgx.Tx, elementID, roleKey string) (bool, error) {
	return changesql.New(tx).HasHolder(ctx, changesql.HasHolderParams{ElementID: &elementID, RoleKey: roleKey})
}

func recordProjectTransfer(ctx context.Context, tx pgx.Tx, actor engine.Actor, req, proj *engine.Element, created, additional bool) error {
	project := struct {
		Project string `json:"project"`
	}{Project: proj.Key}
	if err := engine.AddActivity(ctx, tx, req.ID, actor.MemberID, "project", "created", project, nil); err != nil {
		return err
	}
	request := struct {
		Request string `json:"request"`
	}{Request: req.Key}
	if err := engine.AddActivity(ctx, tx, proj.ID, actor.MemberID, "project", "request", request, nil); err != nil {
		return err
	}
	payload := struct {
		Request    string `json:"request"`
		NewProject bool   `json:"new_project"`
		Additional bool   `json:"additional"`
	}{Request: req.Key, NewProject: created, Additional: additional}
	return audit.AppendPayload(ctx, tx, audit.Event{Action: "project.from_request", EntityType: core.TypeProject, EntityID: proj.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, payload)
}

// Chi eredita il ruolo riceve lo stesso avviso di chi lo ottiene dall'editor dei ruoli.
func inheritProjectRoles(ctx context.Context, tx pgx.Tx, actor engine.Actor, requestID, projectID string) error {
	given, err := changesql.New(tx).InheritRoles(ctx, changesql.InheritRolesParams{RequestID: &requestID, ProjectID: projectID})
	if err != nil {
		return err
	}
	for _, h := range given {
		if h.MemberID == nil && h.GroupID == nil {
			continue
		}
		notice := notify.Notice{Kind: notify.KindRole, ElementID: projectID, ActorID: actor.MemberID}
		if h.MemberID != nil {
			notice.Members = []string{*h.MemberID}
		}
		if h.GroupID != nil {
			notice.Groups = []string{*h.GroupID}
		}
		payload := struct {
			Role     string `json:"role"`
			RoleName string `json:"role_name"`
			Group    bool   `json:"group"`
		}{Role: h.Key, RoleName: h.Name, Group: h.GroupID != nil}
		if _, err := notify.EmitPayload(ctx, tx, notice, payload); err != nil {
			return err
		}
	}
	return nil
}

func buildPhaseNames() []string {
	var out []string
	for _, phs := range templatePhases {
		for _, p := range phs {
			if p.build && !slices.Contains(out, p.name) {
				out = append(out, p.name)
			}
		}
	}
	return out
}

func keysOf(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

func valuesOf(m map[string]string) []string {
	ks := keysOf(m)
	out := make([]string, len(ks))
	for i, k := range ks {
		out[i] = m[k]
	}
	return out
}

// ForceState porta una voce in una fase senza passaggio (migrazione dagli impatti).
func ForceState(ctx context.Context, tx pgx.Tx, id, typeKey, state string) error {
	return changesql.New(tx).SetState(ctx, changesql.SetStateParams{ID: id, Key: typeKey, Name: state})
}
