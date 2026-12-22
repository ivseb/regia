package plan

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/notify"
	"regia/internal/modules/planning"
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
	st, err := core.GetSettings(ctx, tx)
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
		BodyText: in.BodyText, ParentID: in.confidentialParent, DeferStart: true})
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
	req, err := s.Eng.Get(ctx, tx, actor, requestRef)
	if err != nil {
		return nil, false, err
	}
	if req.TypeKey != core.RequestType {
		return nil, false, engine.ErrNotFound
	}
	if !engine.WritesOn(actor, req.UnitID, req.SharedWrite) {
		ok, err := engine.HasRoleWith(ctx, tx, req.ID, actor.MemberID, engine.CapCreatesProject)
		if err != nil || !ok {
			return nil, false, core.FirstErr(err, engine.ErrForbidden)
		}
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
	return s.FromRequestElement(ctx, tx, core.SysActor(actor), req, targetID)
}

// RequestRoles sono i ruoli che chi crea il progetto dalla richiesta sceglie nel modulo «Crea il
// progetto»: il PM e, se la richiesta non lo ha, il referente di business.
type RequestRoles struct {
	ManagerID       string `json:"manager_id"`
	BusinessOwnerID string `json:"business_owner_id"`
}

// FromRequestWithRoles crea il progetto dalla richiesta approvata come FromRequest e poi assegna i
// ruoli scelti. Il PM è quello scelto; senza scelta resta quello ereditato dalla richiesta o, se la
// richiesta non lo ha, diventa chi crea il progetto. Il referente di business si eredita se c'è;
// altrimenti vale quello scelto (facoltativo). Se il progetto c'era già, i ruoli non si toccano.
func (s *Service) FromRequestWithRoles(ctx context.Context, tx pgx.Tx, actor engine.Actor, requestRef string, roles RequestRoles) (*engine.Element, bool, error) {
	proj, created, err := s.FromRequest(ctx, tx, actor, requestRef, "")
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
			if proj, err = s.SetManager(ctx, tx, sys, proj.ID, pm, 0); err != nil {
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

// restartFromCancelled gestisce la richiesta che aveva già un progetto: stop dice che non si crea né si collega nulla
// (progetto non annullato o destinazione indicata); altrimenti scollega il progetto annullato e lo lascia tra i collegamenti.
func (s *Service) restartFromCancelled(ctx context.Context, tx pgx.Tx, q *changesql.Queries, actor, sys engine.Actor, req *engine.Element, existing, targetID string) (*engine.Element, bool, error) {
	el, err := s.Eng.Get(ctx, tx, sys, existing)
	if err != nil || el.StateCategory != "cancelled" || targetID != "" {
		return el, true, err
	}
	// Il progetto di prima è stato annullato e la richiesta è tornata in portafoglio: ne nasce uno nuovo. La
	// richiesta ha un progetto solo: il legame passa al nuovo e quello annullato resta tra i suoi collegamenti.
	if err := q.UnlinkRequest(ctx, changesql.UnlinkRequestParams{RequestID: req.ID, ProjectID: el.ID}); err != nil {
		return nil, false, err
	}
	if _, err := s.Eng.AddLink(ctx, tx, core.SysActor(actor), req.ID, "relates", "", el.ID); err != nil {
		return nil, false, err
	}
	return el, false, nil
}

// projectForRequest dà il progetto a cui collegare la richiesta: quello indicato o uno nuovo con titolo e testo della richiesta.
func (s *Service) projectForRequest(ctx context.Context, tx pgx.Tx, q *changesql.Queries, actor, sys engine.Actor, req *engine.Element, targetID string) (*engine.Element, error) {
	var proj *engine.Element
	var err error
	created := targetID == ""
	if created {
		in := ProjectInput{Title: req.Title, BodyText: req.BodyText}
		// Copiamo titolo e testo. Il legame in project_requests da solo non propaga
		// la riservatezza al progetto e ai suoi figli (WP, attività e milestone).
		if req.Confidential {
			in.confidentialParent = req.ID
		}
		if proj, err = s.createProject(ctx, tx, actor, in); err != nil {
			return nil, err
		}
		if req.StartAt != nil && req.DueAt != nil {
			if err := q.SetDates(ctx, changesql.SetDatesParams{ID: proj.ID, StartAt: req.StartAt, DueAt: req.DueAt}); err != nil {
				return nil, err
			}
		}
	} else if proj, err = s.Eng.Get(ctx, tx, sys, targetID); err != nil {
		return nil, err
	}
	return proj, nil
}

// FromRequestElement crea il progetto di una richiesta approvata, o restituisce quello già nato; il secondo valore dice se è nuovo.
func (s *Service) FromRequestElement(ctx context.Context, tx pgx.Tx, actor engine.Actor, req *engine.Element, targetID string) (*engine.Element, bool, error) {
	sys := engine.Actor{MemberID: actor.MemberID, AccountID: actor.AccountID, IP: actor.IP, Permissions: []string{"element.read"}}
	q := changesql.New(tx)
	existing, err := q.RequestProject(ctx, req.ID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, false, err
	}
	restart := err == nil
	if restart {
		el, stop, err := s.restartFromCancelled(ctx, tx, q, actor, sys, req, existing, targetID)
		if stop || err != nil {
			return el, false, err
		}
	}
	ok, err := RequestApproved(ctx, tx, req)
	if err != nil {
		return nil, false, err
	}
	if !ok {
		return nil, false, engine.InvalidCode("validation.projects.request_not_approved", "request", "la richiesta non è ancora approvata: diventa un progetto dopo l'approvazione")
	}
	created := targetID == ""
	proj, err := s.projectForRequest(ctx, tx, q, actor, sys, req, targetID)
	if err != nil {
		return nil, false, err
	}
	if err := q.LinkRequest(ctx, changesql.LinkRequestParams{ProjectID: proj.ID, RequestID: req.ID}); err != nil {
		return nil, false, err
	}
	if err := inheritProjectRoles(ctx, tx, actor, req.ID, proj.ID); err != nil {
		return nil, false, err
	}
	if err := s.impactsToWorkPackages(ctx, tx, actor, proj.ID, req.ID, restart); err != nil {
		return nil, false, err
	}
	if created {
		if proj, err = s.Eng.StartProcess(ctx, tx, actor, proj); err != nil {
			return nil, false, err
		}
		if s.AfterCreate != nil {
			if err := s.AfterCreate(ctx, tx, actor, proj); err != nil {
				return nil, false, err
			}
		}
	}
	if err := recordProjectTransfer(ctx, tx, actor, req, proj, created); err != nil {
		return nil, false, err
	}
	return proj, created, nil
}

func recordProjectTransfer(ctx context.Context, tx pgx.Tx, actor engine.Actor, req, proj *engine.Element, created bool) error {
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
	}{Request: req.Key, NewProject: created}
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

// impactsToWorkPackages: ogni intervento operativo della richiesta diventa un work package agile del
// progetto, con applicazione, team, stima, date e dipendenze; l'impatto resta (ext_impact) e
// il work package lo cita, così l'epic del team (figlio dell'impatto) ne porta l'avanzamento.
// Le parti nascono nell'ordine di priorità delle aree (architecture/impacts_order.go): prima quelle che hanno
// un posto, poi le altre. La priorità non si copia: la parte la legge dall'area (part.go).
func (s *Service) impactsToWorkPackages(ctx context.Context, tx pgx.Tx, actor engine.Actor, projectID, requestID string, restart bool) error {
	q := changesql.New(tx)
	buildNames, err := buildPhaseNamesOf(ctx, tx, projectID)
	if err != nil {
		return err
	}
	phaseID, err := q.BuildPhase(ctx, changesql.BuildPhaseParams{ProjectID: projectID, Names: buildNames})
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	list, err := q.PendingImpacts(ctx, changesql.PendingImpactsParams{RequestID: requestID, Restart: restart, ProjectID: projectID})
	if err != nil {
		return err
	}
	wpOf := map[string]string{}
	for _, i := range list {
		mode := core.ModeAgile
		in := ItemInput{Kind: core.TypeWorkPackage, Title: i.Application, PhaseID: phaseID,
			Mode: &mode, ApplicationID: &i.ApplicationID, TeamID: i.TeamID, EffortDays: i.EstimateEffortDays, impactID: i.ElementID}
		if restart {
			// Il vecchio piano mantiene l'epic originale. Accettando la nuova parte
			// il team ne crea una nuova, figlia del WP, come per una parte autonoma.
			in.impactID, in.restartImpactID = "", i.ElementID
		}
		wp, err := s.createItem(ctx, tx, actor, projectID, in)
		if err != nil {
			return fmt.Errorf("work package dall'impatto %s: %w", i.Title, err)
		}
		wpOf[i.ElementID] = wp.ID
		if i.StartAt != nil && i.DueAt != nil {
			if err := q.SetDates(ctx, changesql.SetDatesParams{ID: wp.ID, StartAt: i.StartAt, DueAt: i.DueAt}); err != nil {
				return err
			}
		}
		// Lo stato segue quello dell'impatto: avviato, chiuso o annullato. Un impatto in analisi o stimato non è
		// lavoro avviato: finché sotto non c'è un'epic del team, la parte nasce da pianificare e l'area la accetta.
		target := map[string]string{"in_progress": "In corso", "done": "Completato", "cancelled": "Annullato"}[i.Category]
		if i.Category == "in_progress" && !i.HasWork {
			target = ""
		}
		if target != "" && !restart {
			if err := ForceState(ctx, tx, wp.ID, core.TypeWorkPackage, target); err != nil {
				return err
			}
		}
	}
	// Dipendenze tra impatti → dipendenze fine→inizio tra work package.
	err = q.CopyDependencies(ctx, changesql.CopyDependenciesParams{ImpactIds: keysOf(wpOf), PackageIds: valuesOf(wpOf),
		CreatedBy: sqlval.OptionalString(actor.MemberID)})
	if err != nil || len(wpOf) < 2 {
		return err
	}
	// Verifica anche le relazioni storiche, prima di confermare la conversione.
	el, err := s.Eng.Get(ctx, tx, engine.SystemReader, projectID)
	if err != nil {
		return err
	}
	p, err := s.LoadPlan(ctx, tx, el)
	if err != nil {
		return err
	}
	return planning.NewScheduler(p.Tasks()).CheckCycle()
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
