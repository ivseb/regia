package todo

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	pgx "github.com/jackc/pgx/v5"

	responsibilitieshttp "regia/internal/api/responsibilities"
	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/modules/continuity"
	"regia/internal/modules/deadlines"
	"regia/internal/modules/devsecops"
	"regia/internal/modules/grc"
	"regia/internal/modules/projects"
	"regia/internal/modules/risk"
	"regia/internal/modules/todo"
	"regia/internal/platform/modules"
	"regia/internal/platform/rbac"
	"regia/internal/platform/sqlval"
)

// hasOwn: il permesso è dato davvero, non solo per via dell'amministratore.
func hasOwn(a engine.Actor, perm string) bool { return slices.Contains(a.Permissions, perm) }

// forbiddenIsEmpty: una sezione che l'attore non può leggere è vuota, non un errore.
func forbiddenIsEmpty(err error) error {
	if errors.Is(err, engine.ErrForbidden) || errors.Is(err, engine.ErrNotFound) {
		return nil
	}
	return err
}

func stepOf(st *engine.AdvanceStep) *todoTransition {
	if st == nil {
		return nil
	}
	b := st.Blocked
	if b == nil {
		b = []string{}
	}
	var gates []engine.GateResult
	for _, g := range st.Gates {
		if !g.Passed || g.Warning {
			gates = append(gates, g)
		}
	}
	return &todoTransition{To: st.To, Label: st.Label, Forward: st.Forward, CommentRequired: st.CommentRequired, Blocked: b,
		Confirm: st.Confirm, Gates: gates}
}

func capItems(items []todoItem) ([]todoItem, bool) {
	if len(items) > todoLimit {
		return items[:todoLimit], true
	}
	if items == nil {
		items = []todoItem{}
	}
	return items, false
}

// collectSections riempie le sezioni nuove e i loro numeri. Restituisce true se una lista è stata tagliata.
func (s *Server) collectSections(ctx context.Context, tx pgx.Tx, off map[string]bool, actor engine.Actor, out *todoResponse, full bool) (bool, error) {
	more := false
	type section struct {
		on   bool
		get  func() ([]todoItem, error)
		dst  *[]todoItem
		cnt  *int
		name string
	}
	c := &out.Counts
	for _, sec := range []section{
		{!off["demand"], func() ([]todoItem, error) {
			// Prima il budget della propria area da dividere e i budget da preparare che altri aspettano (todo_budget.go), poi le richieste da far avanzare.
			asks, err := todo.BudgetWork(ctx, tx, actor)
			if err != nil {
				return nil, err
			}
			// Poi le richieste di chiusura dei richiedenti (todo_closing.go).
			closes, err := s.todoCloseAsks(ctx, tx, actor)
			if err != nil {
				return nil, err
			}
			reqs, err := s.todoRequests(ctx, tx, actor)
			if err != nil {
				return nil, err
			}
			// E quelle tornate a chi governa la domanda perché il progetto è stato annullato (todo_canceled_project.go).
			back, err := s.todoCancelledProject(ctx, tx, actor, reqs)
			return append(append(append(asks, closes...), back...), reqs...), err
		}, &out.Requests, &c.Requests, "requests"},
		{!off["projects"], func() ([]todoItem, error) {
			// Prima gli aggiornamenti dello status report chiesti al PM (todo_update.go).
			asks, err := todo.UpdateAsks(ctx, tx, actor.MemberID)
			if err != nil {
				return nil, err
			}
			items, err := s.todoProjects(ctx, tx, actor)
			return append(asks, items...), err
		}, &out.Projects, &c.Projects, "projects"},
		{!off["testing"], func() ([]todoItem, error) { return s.todoTests(ctx, tx, actor) }, &out.Tests, &c.Tests, "tests"},
		{!off["devsecops"], func() ([]todoItem, error) { return s.todoSecurity(ctx, tx, actor) }, &out.Security, &c.Security, "security"},
		{true, func() ([]todoItem, error) { return s.todoDeadlines(ctx, tx, actor, off) }, &out.Deadlines, &c.Deadlines, "deadlines"},
		{!off["grc"], func() ([]todoItem, error) { return s.todoAudit(ctx, tx, actor) }, &out.Audit, &c.Audit, "audit"},
		{true, func() ([]todoItem, error) { return s.todoChecks(ctx, tx, actor, off) }, &out.Checks, &c.Checks, "checks"},
		{!off["knowledge"], func() ([]todoItem, error) { return s.todoReadings(ctx, tx, actor) }, &out.Readings, &c.Readings, "readings"},
		// Altri compiti (todo_tasks.go): rischi, sedute, richieste dell'auditor nel perimetro.
		{!off["grc"], func() ([]todoItem, error) { return todo.Risks(ctx, tx, actor) }, &out.Risks, &c.Risks, "risks"},
		{modules.AnyOn(off, bodyModules...), func() ([]todoItem, error) {
			items, quiet, err := todo.Meetings(ctx, tx, actor)
			out.QuietWindows = quiet
			return items, err
		}, &out.Meetings, &c.Meetings, "meetings"},
		{!off["grc"], func() ([]todoItem, error) { return s.todoAuditWatch(ctx, tx, actor) }, &out.AuditWatch, &c.AuditWatch, "audit_watch"},
		// In attesa di altri (todo_waiting.go): le firme e le approvazioni che ho chiesto io.
		{true, func() ([]todoItem, error) { return s.todoWaiting(ctx, tx, actor) }, &out.Waiting, &c.Waiting, "waiting"},
	} {
		*sec.dst = []todoItem{}
		if !sec.on {
			continue
		}
		items, err := sec.get()
		if err = forbiddenIsEmpty(err); err != nil {
			return false, err
		}
		items, cut := capItems(items)
		more = more || cut
		*sec.cnt = len(items)
		if full {
			*sec.dst = items
		}
	}
	return more, nil
}

// stakeholderOf dice di chi sono le richieste da cercare: chi amministra riceve anche quelle affidate a un gruppo vuoto.
func stakeholderOf(ctx context.Context, tx pgx.Tx, actor engine.Actor) (todo.Stakeholder, error) {
	who := todo.Stakeholder{MemberID: actor.MemberID}
	if !shared.ActorAdmin(actor) {
		return who, nil
	}
	var err error
	who.EmptyGroups, err = todo.EmptyGroups(ctx, tx)
	return who, err
}

func (s *Server) todoRequests(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]todoItem, error) {
	if actor.MemberID == "" {
		return nil, nil
	}
	// Prima si cercano i ruoli dell'attore. Senza incarichi si evita la scansione delle richieste.
	who, err := stakeholderOf(ctx, tx, actor)
	if err != nil {
		return nil, err
	}
	involved, err := todo.MemberHasStakes(ctx, tx, who)
	if err != nil || !involved {
		return nil, err
	}
	phases, err := s.advancePhases(ctx, tx, who)
	if err != nil {
		return nil, err
	}
	if len(phases) == 0 {
		return nil, nil
	}
	cands, err := todo.AdvanceCandidates(ctx, tx, who, phases)
	if err != nil {
		return nil, err
	}
	visible := make(map[string]*engine.Element, len(cands))
	var ids []string
	for _, c := range cands {
		el, err := s.Engine.Get(ctx, tx, actor, c.ID)
		if err != nil {
			if forbiddenIsEmpty(err) == nil {
				continue
			}
			return nil, err
		}
		visible[c.ID] = el
		ids = append(ids, c.ID)
	}
	preview, err := s.Requirements.WithRequestPreviews(ctx, tx, ids)
	if err != nil {
		return nil, err
	}
	var out []todoItem
	for _, c := range cands {
		el := visible[c.ID]
		if el == nil {
			continue
		}
		it, ok, err := s.requestToAdvance(ctx, tx, preview, actor, who, c, el)
		if err != nil {
			return nil, err
		}
		if ok {
			out = append(out, it)
		}
	}
	return out, nil
}

// advancePhases elenca le fasi da far avanzare, nella forma «versione:fase»; dipendono dalla versione del processo e si leggono una volta per versione.
func (s *Server) advancePhases(ctx context.Context, tx pgx.Tx, who todo.Stakeholder) ([]string, error) {
	pairs, err := todo.RequestTypeVersions(ctx, tx, who)
	if err != nil {
		return nil, err
	}
	var phases []string
	for _, x := range pairs {
		var ver *string
		if x.Version != "" {
			ver = &x.Version
		}
		ph, err := s.Engine.AdvancePhasesOf(ctx, tx, x.Type, ver)
		if err != nil {
			return nil, err
		}
		for name := range ph {
			phases = append(phases, x.Version+":"+name)
		}
	}
	return phases, nil
}

// requestToAdvance compone la voce di una richiesta che l'attore deve far avanzare; ok è falso se la richiesta non è sua da muovere.
func (s *Server) requestToAdvance(ctx context.Context, tx pgx.Tx, preview context.Context, actor engine.Actor, who todo.Stakeholder, c todo.AdvanceCandidate, el *engine.Element) (todoItem, bool, error) {
	kind, st, err := s.Engine.NextStep(preview, tx, actor, el)
	if err != nil {
		return todoItem{}, false, err
	}
	if st == nil && len(who.EmptyGroups) > 0 {
		return s.requestNobodyMoves(ctx, tx, preview, actor, who, c, el)
	}
	if st == nil || (kind == engine.AdvanceResubmit && (c.From == "" || strings.EqualFold(c.From, el.State))) {
		return todoItem{}, false, nil
	}
	ok, err := todo.StepIsMine(ctx, tx, actor.MemberID, el, kind, st)
	if err != nil {
		return todoItem{}, false, err
	}
	if !ok {
		return todoItem{}, false, nil
	}
	it := todoItem{Kind: kind, ID: el.ID, Key: el.Key, Title: el.Title, State: el.State, Step: stepOf(st)}
	if kind == engine.AdvanceStart {
		// Il progetto nato dalla richiesta è ancora da impostare: prima quello (todo_tasks.go).
		setup, err := todo.ProjectToSetUp(ctx, tx, el.ID)
		if err != nil {
			return todoItem{}, false, err
		}
		if setup != nil {
			it.Kind, it.Step = "project_setup", nil
			it.Context, it.ContextKey, it.ContextID = setup.Context, setup.ContextKey, setup.ContextID
		} else if prj, err := todo.ProjectOfRequest(ctx, tx, el.ID); err != nil {
			return todoItem{}, false, err
		} else if prj != nil {
			// L'esecuzione si avvia sul progetto: la richiesta avanza con lui, senza un secondo «Avvia».
			it.Kind, it.Step = "project_follow", nil
			it.Context, it.ContextKey, it.ContextID = prj.Context, prj.ContextKey, prj.ContextID
		}
	}
	if kind == engine.AdvanceResubmit {
		it.Note, it.By, it.Since = c.Comment, c.By, c.At
	} else {
		it.Since = c.At
	}
	return it, true, nil
}

// requestNobodyMoves compone la voce per chi amministra quando il passaggio spetta a un gruppo vuoto: lo può fare d'ufficio,
// con la motivazione, ma la cosa da sapere è che nel gruppo non c'è nessuno.
func (s *Server) requestNobodyMoves(ctx context.Context, tx pgx.Tx, preview context.Context, actor engine.Actor, who todo.Stakeholder, c todo.AdvanceCandidate, el *engine.Element) (todoItem, bool, error) {
	kind, st, err := s.Engine.NextStepForced(preview, tx, actor, el)
	if err != nil || st == nil || kind == engine.AdvanceResubmit {
		return todoItem{}, false, err
	}
	nobody, err := todo.StepUnattended(ctx, tx, who, el.ID, st)
	if err != nil || !nobody {
		return todoItem{}, false, err
	}
	return todoItem{Kind: kind, ID: el.ID, Key: el.Key, Title: el.Title, State: el.State, Step: stepOf(st), Since: c.At, Unattended: true}, true, nil
}

func (s *Server) todoProjects(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]todoItem, error) {
	if actor.MemberID == "" {
		return nil, nil
	}
	ws, err := projects.WaitingFor(ctx, tx, actor.MemberID, todoLimit+1)
	if err != nil {
		return nil, err
	}
	var out []todoItem
	for _, w := range ws {
		since := w.Since
		out = append(out, todoItem{Kind: w.Kind, ID: w.ID, Key: w.Key, Title: w.Title, Context: w.Project.Title, ContextKey: w.Project.Key, ContextID: w.Project.ID,
			Parent: w.WorkPackage.Title, ParentKey: w.WorkPackage.Key, Note: w.Note, By: sqlval.Deref(w.By), Since: &since, Percent: w.Percent, Amount: w.AmountCents})
	}
	// Work package proposti: quelli in cui l'attore ha un ruolo e può fare il passo in avanti che il
	// processo riserva a un ruolo (per il processo di partenza «Accetta il work package»).
	wps, err := todo.ProposedWorkPackages(ctx, tx, actor.MemberID)
	if err != nil {
		return nil, err
	}
	for _, x := range wps {
		el, err := s.Engine.Get(ctx, tx, actor, x.ID)
		if err != nil {
			if forbiddenIsEmpty(err) == nil {
				continue
			}
			return nil, err
		}
		steps, err := s.Engine.ForwardSteps(ctx, tx, actor, el)
		if err != nil {
			return nil, err
		}
		for i := range steps {
			if len(steps[i].Roles) == 0 {
				continue
			}
			since := el.UpdatedAt
			out = append(out, todoItem{Kind: "wp", ID: el.ID, Key: el.Key, Title: el.Title, State: el.State, Context: x.ProjectTitle, ContextKey: x.ProjectKey, ContextID: x.ProjectID,
				Since: &since, Step: stepOf(&steps[i])})
			break
		}
	}
	return out, nil
}

func (s *Server) todoTests(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]todoItem, error) {
	if s.TestManagement == nil || actor.MemberID == "" {
		return nil, nil
	}
	items, err := s.TestManagement.Mine(ctx, tx, actor)
	if err != nil {
		return nil, err
	}
	var out []todoItem
	mine := []string{}
	for _, it := range items {
		mine = append(mine, it.Cycle.ID)
		out = append(out, todoItem{Kind: "test", ID: it.ID, Key: it.CaseKey, Title: it.CaseTitle, State: it.Status, Context: it.Cycle.Name, ContextID: it.Cycle.ID,
			Resume: it.OpenRunID != nil})
	}
	// I cicli aperti del mio gruppo con casi non eseguiti dai colleghi: altrimenti «Hai finito» è falso.
	cycles, err := todo.GroupCycles(ctx, tx, actor, mine)
	return append(out, cycles...), err
}

func (s *Server) todoSecurity(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]todoItem, error) {
	if s.DevSecOps == nil || actor.MemberID == "" {
		return nil, nil
	}
	conv := func(v devsecops.VulnItem, kind string) todoItem {
		it := todoItem{Kind: kind, ID: v.ID, Key: v.CVE, Title: sqlval.Deref(v.Package), Context: sqlval.Deref(v.App), ContextKey: sqlval.Deref(v.AppKey), State: v.StageName,
			Late: v.Overdue, Severity: v.Severity}
		if v.DueAt != nil {
			it.Due = v.DueAt.UTC().Format(time.RFC3339)
		}
		if kind == "vuln_team" {
			it.Note = sqlval.Deref(v.Team)
		}
		return it
	}
	var out []todoItem
	mine, err := s.DevSecOps.ListVulns(ctx, tx, actor, devsecops.VulnFilter{Mine: true, Stage: "open", Limit: 150})
	if err != nil {
		return nil, err
	}
	for _, v := range mine.Items {
		out = append(out, conv(v, "vuln"))
	}
	// Scadute senza assegnatario nei team che guido: nessun altro le vede come proprie.
	teams, err := todo.LedTeamIDs(ctx, tx, actor.MemberID)
	if err != nil {
		return nil, err
	}
	for _, team := range teams {
		l, err := s.DevSecOps.ListVulns(ctx, tx, actor, devsecops.VulnFilter{Team: team, Due: "overdue", Limit: 150})
		if err != nil {
			return nil, err
		}
		for _, v := range l.Items {
			if v.AssigneeID == nil {
				out = append(out, conv(v, "vuln_team"))
			}
		}
	}
	return out, nil
}

func (s *Server) todoDeadlines(ctx context.Context, tx pgx.Tx, actor engine.Actor, off map[string]bool) ([]todoItem, error) {
	var out []todoItem
	if s.Risk != nil && !off[modules.GRC] && actor.Has(risk.PermIncident) {
		ns, err := s.Risk.OpenNotifications(ctx, tx)
		if err != nil {
			return nil, err
		}
		for _, n := range ns {
			it := todoItem{Kind: "notification", ID: n.ID, Key: n.IncidentKey, Title: n.Incident, Context: n.SchemeName, State: n.StageName,
				Late: n.Seconds != nil && *n.Seconds < 0}
			if n.DueAt != nil {
				it.Due = n.DueAt.UTC().Format(time.RFC3339)
			}
			out = append(out, it)
		}
	}
	if s.Privacy != nil && !off[modules.GRC] && actor.Has(rbac.PrivacyWrite) {
		bs, err := s.Privacy.Breaches(ctx, tx, actor, false)
		if err != nil {
			return nil, forbiddenIsEmpty(err)
		}
		for _, b := range bs {
			if b.Status != "open" && b.Status != "overdue" {
				continue
			}
			out = append(out, todoItem{Kind: "breach", ID: b.ID, Key: b.Key, Title: b.Title, State: b.Phase, Due: b.DeadlineAt.UTC().Format(time.RFC3339),
				Late: b.Status == "overdue"})
		}
	}
	return append(out, s.todoWaivers(ctx, tx, actor)...), nil
}

// todoWaivers: deroghe, eccezioni e piani nella finestra di rinnovo (o scaduti da poco), e tappe dei piani da fare,
// per chi può rinnovare o segnare la tappa (waivers.go, coda delle scadenze).
func (s *Server) todoWaivers(ctx context.Context, tx pgx.Tx, actor engine.Actor) []todoItem {
	q, err := deadlines.List(ctx, tx, actor, deadlines.Filter{Today: s.Requirements.Now()})
	if err != nil {
		return nil
	}
	var out []todoItem
	for _, it := range q.Items {
		can := actor.Has(rbac.ElementWrite)
		switch {
		case it.Kind == deadlines.KindTappa:
			can = can || (it.OwnerID != "" && it.OwnerID == actor.MemberID)
		case slices.Contains(it.Actions, deadlines.ActionRenew):
		default:
			continue
		}
		if !can {
			continue
		}
		out = append(out, todoItem{Kind: "waiver", ID: it.ID, Key: it.Key, Title: it.Object, Context: it.Class, ContextKey: it.Kind, State: it.Status,
			Due: it.DueOn, Late: it.DaysLeft < 0, Note: it.Body})
	}
	return out
}

func (s *Server) todoAudit(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]todoItem, error) {
	if s.GRC == nil {
		return nil, nil
	}
	reqs, err := s.GRC.MyRequests(ctx, tx, actor)
	if err != nil {
		return nil, err
	}
	var out []todoItem
	for _, q := range reqs {
		at := q.RequestedAt
		out = append(out, todoItem{Kind: "audit", ID: q.ID, Title: q.Title, Context: q.Control.Title, ContextKey: q.Control.Key, ContextID: q.Control.ID,
			Due: q.Due, Late: q.Overdue, By: q.RequestedBy, Since: &at, Note: q.Engagement})
	}
	return out, nil
}

// ownOrFallback: la coda del permesso va all'attore perché lo ha di suo, oppure perché amministra e
// nessuno lo ha di suo (allora fallback è la chiave dell'azione da mostrare).
// people sono le persone di «Chi fa cosa», lette una volta sola e solo per l'amministratore.
func ownOrFallback(actor engine.Actor, people []responsibilitieshttp.DutyHolder, perm, duty string) (ok bool, fallback string) {
	if hasOwn(actor, perm) {
		return true, ""
	}
	if !shared.ActorAdmin(actor) || !responsibilitieshttp.NobodyHasOwn(people, perm) {
		return false, ""
	}
	return true, duty
}

func (s *Server) todoChecks(ctx context.Context, tx pgx.Tx, actor engine.Actor, off map[string]bool) ([]todoItem, error) {
	var out []todoItem
	var people []responsibilitieshttp.DutyHolder
	if shared.ActorAdmin(actor) {
		// Azioni che nessuno, a parte l'amministratore, può fare nei moduli accesi: una voce sola.
		var err error
		if people, err = responsibilitieshttp.LoadDutyHolders(ctx, tx); err != nil {
			return nil, err
		}
		items, err := responsibilitieshttp.DutiesCoverageOf(ctx, tx, off, people)
		if err != nil {
			return nil, err
		}
		if n := responsibilitieshttp.BlockingGaps(items); n > 0 {
			out = append(out, todoItem{Kind: "coverage", ID: "chi-fa-cosa", Title: "", Note: strconv.Itoa(n)})
		}
	}
	evOK, evFallback := false, ""
	if !off["grc"] && actor.MemberID != "" {
		evOK, evFallback = ownOrFallback(actor, people, grc.PermAdmin, "grc_admin")
	}
	if evOK {
		// Evidenze in bozza da validare: mai da chi le ha caricate, salvo che amministri (come grc.Validate).
		ev, err := todo.DraftEvidence(ctx, tx, actor.MemberID, engine.ActsAsAdmin(actor), evFallback)
		if err != nil {
			return nil, err
		}
		out = append(out, ev...)
	}
	if !off["knowledge"] && s.Knowledge != nil {
		docs, err := s.documentsToReview(ctx, tx, actor)
		if err != nil {
			return nil, err
		}
		out = append(out, docs...)
	}
	biaOK, biaFallback := false, ""
	if !off["continuity"] {
		biaOK, biaFallback = ownOrFallback(actor, people, continuity.PermApprove, "continuity_approve")
	}
	if biaOK {
		bs, err := todo.BIAInReview(ctx, tx, biaFallback)
		if err != nil {
			return nil, err
		}
		out = append(out, bs...)
	}
	return out, nil
}

// documentsToReview elenca i documenti da rivedere, senza quelli che compaiono già tra le decisioni o tra le attese di altri.
func (s *Server) documentsToReview(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]todoItem, error) {
	var out []todoItem
	td, err := s.Knowledge.ToDoOf(ctx, tx, actor, 150)
	if err != nil {
		return nil, err
	}
	// Un documento che aspetta la mia firma è già tra le «Decisioni»: qui non si ripete.
	decided := map[string]bool{}
	if len(td.Review) > 0 {
		inbox, err := s.Approvals.Inbox(ctx, tx, actor)
		if err != nil {
			return nil, err
		}
		for _, it := range inbox {
			decided[it.ElementKey] = true
		}
	}
	// Un documento che ho mandato io in approvazione e che aspetta altri sta in «In attesa di altri»: qui no.
	if len(td.Review) > 0 && s.Approvals != nil {
		asked, err := s.Approvals.WaitingOn(ctx, tx, actor)
		if err != nil {
			return nil, err
		}
		for _, w := range asked {
			if !w.OnMe {
				decided[w.ElementKey] = true
			}
		}
	}
	for _, d := range td.Review {
		if decided[d.Key] {
			continue
		}
		at := d.UpdatedAt
		out = append(out, todoItem{Kind: "document", ID: d.Key, Key: d.Key, Title: d.Title, Context: d.SpaceName, ContextKey: d.SpaceKey, State: d.State,
			By: d.UpdatedBy, Since: &at})
	}
	return out, nil
}

func (s *Server) todoReadings(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]todoItem, error) {
	if s.Knowledge == nil {
		return nil, nil
	}
	td, err := s.Knowledge.ToDoOf(ctx, tx, actor, todoLimit+1)
	if err != nil {
		return nil, err
	}
	var out []todoItem
	for _, r := range td.Readings {
		it := todoItem{Kind: "reading", ID: r.Key, Key: r.Key, Title: r.Title, Context: r.Name, ContextKey: r.SpaceKey, Late: r.Overdue}
		if r.Due != nil {
			it.Due = *r.Due
		}
		out = append(out, it)
	}
	return out, nil
}
