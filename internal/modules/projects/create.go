package projects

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
	if !actor.Has("element.write") && !actor.Has(PermPlan) {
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
	el, err = s.eng.StartProcess(ctx, tx, actor, el)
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

func (s *Service) createProject(ctx context.Context, tx pgx.Tx, actor engine.Actor, in ProjectInput) (*engine.Element, error) {
	st, err := GetSettings(ctx, tx)
	if err != nil {
		return nil, err
	}
	if in.Template == "" {
		in.Template = st.DefaultTemplate
	}
	if ok, err := ValidTemplate(ctx, tx, in.Template); err != nil {
		return nil, err
	} else if !ok {
		return nil, engine.InvalidCode("validation.projects.template", "template", "modello non ammesso (agile, waterfall, mixed, contract o un modello dell'organizzazione)")
	}
	var start, end *time.Time
	if in.Start != "" || in.End != "" {
		a, err1 := calendar.Parse(in.Start)
		b, err2 := calendar.Parse(in.End)
		if err1 != nil || err2 != nil || b.Before(a) {
			return nil, engine.DateInvalid("start", "date non valide (AAAA-MM-GG, fine dopo l'inizio)")
		}
		start, end = &a, &b
	}
	var deadline *time.Time
	if in.Deadline != "" {
		d, err := calendar.Parse(in.Deadline)
		if err != nil {
			return nil, engine.DateInvalid("deadline", "data non valida, formato AAAA-MM-GG")
		}
		deadline = &d
	}
	if in.ProgramID != "" {
		var ok bool
		if err := tx.QueryRow(ctx, `select exists (select 1 from elements e join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id
			where e.id::text = $1 and t.key = $2 and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)))`, in.ProgramID, TypeProgram).Scan(&ok); err != nil {
			return nil, err
		}
		if !ok {
			return nil, engine.NotFound("program_id", "program", "programma inesistente")
		}
	}
	el, err := s.eng.Create(ctx, tx, actor, engine.CreateInput{SpaceKey: SpaceKey, TypeKey: TypeProject, Title: in.Title,
		BodyText: in.BodyText, ParentID: in.confidentialParent, DeferStart: true})
	if err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `insert into ext_project (tenant_id, element_id, template, program_id, deadline) values (app_tenant(), $1, $2, $3, $4)`,
		el.ID, in.Template, sqlval.Nullable(in.ProgramID), deadline); err != nil {
		return nil, err
	}
	if start != nil {
		if _, err := tx.Exec(ctx, "update elements set start_at = $2, due_at = $3 where id = $1", el.ID, *start, *end); err != nil {
			return nil, err
		}
	}
	if !in.NoPhases {
		phs, err := phasesFor(ctx, tx, in.Template)
		if err != nil {
			return nil, err
		}
		for i, ph := range phs {
			if _, err := tx.Exec(ctx, `insert into plan_phases (tenant_id, project_id, name, ordinal, gate_enabled, gate_from_model) values (app_tenant(), $1, $2, $3, $4, $4)`,
				el.ID, ph.name, i, ph.gate); err != nil {
				return nil, err
			}
		}
	}
	if err := audit.Append(ctx, tx, audit.Event{Action: "project.create", EntityType: TypeProject, EntityID: el.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP,
		Payload: map[string]any{"template": in.Template, "deadline": in.Deadline}}); err != nil {
		return nil, err
	}
	return el, nil
}

// requestApproved: la richiesta ha un'approvazione dello stage-gate concessa, oppure è su una
// fase del percorso principale che viene dopo l'esito «approvato» della sua politica.
func requestApproved(ctx context.Context, tx pgx.Tx, req *engine.Element) (bool, error) {
	if req.StateCategory == "cancelled" {
		return false, nil
	}
	var ok bool
	var approveStates []string
	if err := tx.QueryRow(ctx, `select exists (select 1 from approval_requests where element_id = $1 and subject = 'stage_gate'
			and status in ('approved', 'approved_with_conditions')),
		coalesce((select array_agg(p.rules->'outcomes'->>'approve' order by p.stage) from approval_policies p where p.type_id = $2 and p.active
		   and p.rules->'outcomes'->>'approve' is not null), '{}')`, req.ID, req.TypeID).Scan(&ok, &approveStates); err != nil {
		return false, err
	}
	if ok {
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
	for _, a := range approveStates {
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
	req, err := s.eng.Get(ctx, tx, actor, requestRef)
	if err != nil {
		return nil, false, err
	}
	if req.TypeKey != RequestType {
		return nil, false, engine.ErrNotFound
	}
	if !engine.WritesOn(actor, req.UnitID, req.SharedWrite) {
		ok, err := engine.HasRoleWith(ctx, tx, req.ID, actor.MemberID, engine.CapCreatesProject)
		if err != nil || !ok {
			return nil, false, firstErr(err, engine.ErrForbidden)
		}
	}
	targetID := ""
	if projectRef != "" {
		p, err := s.project(ctx, tx, actor, projectRef)
		if err != nil {
			return nil, false, err
		}
		if ok, err := canPlan(ctx, tx, actor, p.ID); err != nil || !ok {
			return nil, false, firstErr(err, engine.ErrForbidden)
		}
		if err := CheckTransferScope(ctx, tx, req.ID, p.ID); err != nil {
			return nil, false, err
		}
		targetID = p.ID
	}
	return s.fromRequest(ctx, tx, sysActor(actor), req, targetID)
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
	sys := sysActor(actor)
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
	var compatible bool
	err := tx.QueryRow(ctx, `select r.confidential_root_id is null or
     r.confidential_root_id is not distinct from p.confidential_root_id
     from elements r join elements p on p.tenant_id=r.tenant_id
     where r.id=$1 and p.id=$2`, requestID, projectID).Scan(&compatible)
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
	var ok bool
	err := tx.QueryRow(ctx, `select exists (select 1 from role_assignments sh join roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id
		where sh.element_id = $1 and r.key = $2)`, elementID, roleKey).Scan(&ok)
	return ok, err
}

func (s *Service) fromRequest(ctx context.Context, tx pgx.Tx, actor engine.Actor, req *engine.Element, targetID string) (*engine.Element, bool, error) {
	sys := engine.Actor{MemberID: actor.MemberID, AccountID: actor.AccountID, IP: actor.IP, Permissions: []string{"element.read"}}
	var existing *string
	if err := tx.QueryRow(ctx, "select project_id::text from project_requests where request_id = $1", req.ID).Scan(&existing); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, false, err
	}
	if existing != nil {
		el, err := s.eng.Get(ctx, tx, sys, *existing)
		if err != nil || el.StateCategory != "cancelled" || targetID != "" {
			return el, false, err
		}
		// Il progetto di prima è stato annullato e la richiesta è tornata in portafoglio: ne nasce uno nuovo. La
		// richiesta ha un progetto solo: il legame passa al nuovo e quello annullato resta tra i suoi collegamenti.
		if _, err := tx.Exec(ctx, "delete from project_requests where request_id = $1 and project_id = $2", req.ID, el.ID); err != nil {
			return nil, false, err
		}
		if _, err := s.eng.AddLink(ctx, tx, sysActor(actor), req.ID, "relates", "", el.ID); err != nil {
			return nil, false, err
		}
	}
	ok, err := requestApproved(ctx, tx, req)
	if err != nil {
		return nil, false, err
	}
	if !ok {
		return nil, false, engine.InvalidCode("validation.projects.request_not_approved", "request", "la richiesta non è ancora approvata: diventa un progetto dopo l'approvazione")
	}
	var proj *engine.Element
	created := targetID == ""
	if created {
		in := ProjectInput{Title: req.Title, BodyText: req.BodyText}
		// Copiamo titolo e testo. Il legame in project_requests da solo non propaga
		// la riservatezza al progetto e ai suoi figli (WP, attività e milestone).
		if req.Confidential {
			in.confidentialParent = req.ID
		}
		if proj, err = s.createProject(ctx, tx, actor, in); err != nil {
			return nil, false, err
		}
		if req.StartAt != nil && req.DueAt != nil {
			if _, err := tx.Exec(ctx, "update elements set start_at = $2, due_at = $3 where id = $1", proj.ID, *req.StartAt, *req.DueAt); err != nil {
				return nil, false, err
			}
		}
	} else if proj, err = s.eng.Get(ctx, tx, sys, targetID); err != nil {
		return nil, false, err
	}
	if _, err := tx.Exec(ctx, `insert into project_requests (tenant_id, project_id, request_id) values (app_tenant(), $1, $2)`, proj.ID, req.ID); err != nil {
		return nil, false, err
	}
	// Ruoli ereditati dalla richiesta (impostazioni dei progetti).
	// Chi riceve un ruolo così lo deve sapere come chi lo riceve dall'editor dei ruoli: per
	// ogni titolare nuovo parte la notifica di ruolo, come in engine.SetStakeholder.
	inh, err := tx.Query(ctx, `with ins as (
			insert into role_assignments (tenant_id, element_id, role_id, member_id, group_id, holder_unit_id)
			select sh.tenant_id, $2, sh.role_id, sh.member_id, sh.group_id, sh.holder_unit_id from role_assignments sh
			join project_roles pr on pr.tenant_id = sh.tenant_id and pr.role_id = sh.role_id and pr.inherit_from_request
			where sh.element_id = $1 on conflict do nothing
			returning role_id, member_id, group_id)
		select r.key, r.name, coalesce(ins.member_id::text, ''), coalesce(ins.group_id::text, '')
		from ins join roles r on r.id = ins.role_id`, req.ID, proj.ID)
	if err != nil {
		return nil, false, err
	}
	type inherited struct{ key, name, member, group string }
	given, err := pgx.CollectRows(inh, func(r pgx.CollectableRow) (inherited, error) {
		var h inherited
		err := r.Scan(&h.key, &h.name, &h.member, &h.group)
		return h, err
	})
	if err != nil {
		return nil, false, err
	}
	for _, h := range given {
		if h.member == "" && h.group == "" {
			continue
		}
		var members, groups []string
		if h.member != "" {
			members = []string{h.member}
		}
		if h.group != "" {
			groups = []string{h.group}
		}
		if _, err := notify.Emit(ctx, tx, notify.Notice{Kind: notify.KindRole, ElementID: proj.ID, ActorID: actor.MemberID,
			Members: members, Groups: groups,
			Payload: map[string]any{"role": h.key, "role_name": h.name, "group": h.group != ""}}); err != nil {
			return nil, false, err
		}
	}
	if err := s.impactsToWorkPackages(ctx, tx, actor, proj.ID, req.ID, existing != nil); err != nil {
		return nil, false, err
	}
	if created {
		if proj, err = s.eng.StartProcess(ctx, tx, actor, proj); err != nil {
			return nil, false, err
		}
		if s.AfterCreate != nil {
			if err := s.AfterCreate(ctx, tx, actor, proj); err != nil {
				return nil, false, err
			}
		}
	}
	if err := engine.AddActivity(ctx, tx, req.ID, actor.MemberID, "project", "created", map[string]any{"project": proj.Key}, nil); err != nil {
		return nil, false, err
	}
	if err := engine.AddActivity(ctx, tx, proj.ID, actor.MemberID, "project", "request", map[string]any{"request": req.Key}, nil); err != nil {
		return nil, false, err
	}
	if err := audit.Append(ctx, tx, audit.Event{Action: "project.from_request", EntityType: TypeProject, EntityID: proj.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP,
		Payload: map[string]any{"request": req.Key, "new_project": created}}); err != nil {
		return nil, false, err
	}
	return proj, created, nil
}

// impactsToWorkPackages: ogni intervento operativo della richiesta diventa un work package agile del
// progetto, con applicazione, team, stima, date e dipendenze; l'impatto resta (ext_impact) e
// il work package lo cita, così l'epic del team (figlio dell'impatto) ne porta l'avanzamento.
// Le parti nascono nell'ordine di priorità delle aree (architecture/impacts_order.go): prima quelle che hanno
// un posto, poi le altre. La priorità non si copia: la parte la legge dall'area (part.go).
func (s *Service) impactsToWorkPackages(ctx context.Context, tx pgx.Tx, actor engine.Actor, projectID, requestID string, restart bool) error {
	var phaseID *string
	buildNames, err := buildPhaseNamesOf(ctx, tx, projectID)
	if err != nil {
		return err
	}
	if err := tx.QueryRow(ctx, `select id::text from plan_phases where project_id = $1
		order by (name = any($2)) desc, ordinal limit 1`, projectID, buildNames).Scan(&phaseID); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	rows, err := tx.Query(ctx, `select x.element_id::text, e.title, ap.title, x.application_id::text, x.team_id::text,
		x.estimate_effort_days::float8, e.start_at, e.due_at, coalesce(o.category, ''),
		exists (select 1 from elements c join element_types ct on ct.tenant_id = c.tenant_id and ct.id = c.type_id and ct.key = 'epic'
		         where c.tenant_id = e.tenant_id and c.parent_id = e.id and c.deleted_at is null)
		from delivery_impacts x
		join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
		join elements ap on (ap.confidential_root_id is null or conf_viewer_ok(ap.confidential_root_id)) and ap.tenant_id = x.tenant_id and ap.id = x.application_id
		left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
		where x.request_id = $1
		  and (not $2 or coalesce(o.category, '') <> 'cancelled')
		  and not exists (select 1 from ext_work_package w
		    where (w.impact_id = x.element_id and (not $2 or w.project_id = $3))
		       or (w.restart_impact_id = x.element_id and w.project_id = $3))
		order by impact_priority(x.element_id) nulls last, e.number`, requestID, restart, projectID)
	if err != nil {
		return err
	}
	type imp struct {
		id, title, app, appID string
		team                  *string
		effort                *float64
		start, end            *time.Time
		cat                   string
		hasWork               bool
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (imp, error) {
		var i imp
		err := r.Scan(&i.id, &i.title, &i.app, &i.appID, &i.team, &i.effort, &i.start, &i.end, &i.cat, &i.hasWork)
		return i, err
	})
	if err != nil {
		return err
	}
	wpOf := map[string]string{}
	for _, i := range list {
		mode := ModeAgile
		in := ItemInput{Kind: TypeWorkPackage, Title: i.app, PhaseID: sqlval.Deref(phaseID),
			Mode: &mode, ApplicationID: &i.appID, TeamID: i.team, EffortDays: i.effort, impactID: i.id}
		if restart {
			// Il vecchio piano mantiene l'epic originale. Accettando la nuova parte
			// il team ne crea una nuova, figlia del WP, come per una parte autonoma.
			in.impactID, in.restartImpactID = "", i.id
		}
		wp, err := s.createItem(ctx, tx, actor, projectID, in)
		if err != nil {
			return fmt.Errorf("work package dall'impatto %s: %w", i.title, err)
		}
		wpOf[i.id] = wp.ID
		if i.start != nil && i.end != nil {
			if _, err := tx.Exec(ctx, "update elements set start_at = $2, due_at = $3 where id = $1", wp.ID, *i.start, *i.end); err != nil {
				return err
			}
		}
		// Lo stato segue quello dell'impatto: avviato, chiuso o annullato. Un impatto in analisi o stimato non è
		// lavoro avviato: finché sotto non c'è un'epic del team, la parte nasce da pianificare e l'area la accetta.
		target := map[string]string{"in_progress": "In corso", "done": "Completato", "cancelled": "Annullato"}[i.cat]
		if i.cat == "in_progress" && !i.hasWork {
			target = ""
		}
		if target != "" && !restart {
			if err := forceState(ctx, tx, wp.ID, TypeWorkPackage, target); err != nil {
				return err
			}
		}
	}
	// Dipendenze tra impatti → dipendenze fine→inizio tra work package.
	_, err = tx.Exec(ctx, `insert into relations (tenant_id, type_id, source_id, target_id, attrs, created_by)
		select r.tenant_id, r.type_id, s.wp, t.wp, '{"kind": "fs", "lag": 0}'::jsonb, $3
		from relations r
		join relation_types rt on rt.tenant_id = r.tenant_id and rt.id = r.type_id and rt.key = 'depends_on'
		join unnest($1::uuid[], $2::uuid[]) s(imp, wp) on s.imp = r.source_id
		join unnest($1::uuid[], $2::uuid[]) t(imp, wp) on t.imp = r.target_id
		on conflict do nothing`, keysOf(wpOf), valuesOf(wpOf), sqlval.Nullable(actor.MemberID))
	if err != nil || len(wpOf) < 2 {
		return err
	}
	// Verifica anche le relazioni storiche, prima di confermare la conversione.
	el, err := s.eng.Get(ctx, tx, engine.SystemReader, projectID)
	if err != nil {
		return err
	}
	p, err := s.loadPlan(ctx, tx, el)
	if err != nil {
		return err
	}
	return planning.NewScheduler(p.tasks()).CheckCycle()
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

// forceState porta una voce in una fase senza passaggio (migrazione dagli impatti).
func forceState(ctx context.Context, tx pgx.Tx, id, typeKey, state string) error {
	_, err := tx.Exec(ctx, `update elements e set state_id = o.id,
		resolved_at = case when o.category in ('done', 'cancelled') then now() end
		from element_types t join options o on o.tenant_id = t.tenant_id and o.option_set_id = t.state_set_id and o.name = $3
		where e.id = $1 and t.tenant_id = e.tenant_id and t.key = $2`, id, typeKey, state)
	return err
}

func firstErr(err, fallback error) error {
	if err != nil {
		return err
	}
	return fallback
}
