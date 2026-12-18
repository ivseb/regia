package api

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/continuity"
	"regia/internal/modules/deadlines"
	"regia/internal/modules/devsecops"
	"regia/internal/modules/grc"
	"regia/internal/modules/projects"
	"regia/internal/modules/risk"
	"regia/internal/modules/todo"
	"regia/internal/platform/rbac"
	"regia/internal/platform/sqlval"
)

// Le sezioni di «Da fare» aggiunte: tutto il lavoro di chi guarda,
// letto dalle stesse funzioni delle pagine. Ogni voce porta l'azione (il passaggio da fare con un clic,
// o la pagina giusta). Le sezioni:
//
//	requests   richieste da far avanzare: da prendere in carico, pronte per l'approvazione, da avviare,
//	           e quelle rimandate al richiedente (passo da fare in engine/to_advance.go)
//	projects   aggiornamenti dello status report chiesti al PM, SAL e deliverable da accettare (PM, o
//	           PMO senza PM), work package proposti al team
//	tests      esecuzioni di test assegnate (come /testing/mine)
//	security   vulnerabilità assegnate, e quelle scadute senza assegnatario dei team che guido
//	deadlines  notifiche alle autorità (DORA, NIS2) da inviare e violazioni GDPR da notificare
//	audit      richieste dell'auditor rivolte a me (come /grc/audit/requests/mine)
//	checks     evidenze da validare, documenti da rivedere, BIA da approvare
//	readings   prese visione obbligatorie dei documenti
//
// Le code di permesso (evidenze, BIA) vanno a chi ha il permesso proprio, non all'amministratore
// («*»), che altrimenti le vedrebbe tutte. Se però nessuno ha quel permesso di suo, la coda va
// all'amministratore con il segno «fallback» (altrimenti non la vedrebbe nessuno: «Chi fa cosa»).
// Le scadenze normative invece arrivano anche a lui. All'amministratore arriva anche la voce
// «coverage» quando un modulo acceso ha azioni che nessuno può fare.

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
func (s *Server) collectSections(ctx context.Context, tx pgx.Tx, tenantID string, actor engine.Actor, out *todoResponse, full bool) (bool, error) {
	off, err := s.modulesOff(ctx, tenantID)
	if err != nil {
		return false, err
	}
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
			// Prima i budget da preparare che altri aspettano (todo_budget.go), poi le richieste da far avanzare.
			asks, err := todo.BudgetAsks(ctx, tx, actor)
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
		{!off["grc"], func() ([]todoItem, error) { return s.todoDeadlines(ctx, tx, actor) }, &out.Deadlines, &c.Deadlines, "deadlines"},
		{!off["grc"], func() ([]todoItem, error) { return s.todoAudit(ctx, tx, actor) }, &out.Audit, &c.Audit, "audit"},
		{true, func() ([]todoItem, error) { return s.todoChecks(ctx, tx, actor, off) }, &out.Checks, &c.Checks, "checks"},
		{!off["knowledge"], func() ([]todoItem, error) { return s.todoReadings(ctx, tx, actor) }, &out.Readings, &c.Readings, "readings"},
		// Altri compiti (todo_tasks.go): rischi, sedute, richieste dell'auditor nel perimetro.
		{!off["grc"], func() ([]todoItem, error) { return todo.Risks(ctx, tx, actor) }, &out.Risks, &c.Risks, "risks"},
		{!off["demand"], func() ([]todoItem, error) {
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

// ---------------------------------------------------------------------
// Richieste da far avanzare

func (s *Server) todoRequests(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]todoItem, error) {
	if actor.MemberID == "" {
		return nil, nil
	}
	// Prima si cercano i ruoli dell'attore. Senza incarichi si evita la scansione delle richieste.
	involved, err := todo.MemberHasStakes(ctx, tx, actor.MemberID)
	if err != nil || !involved {
		return nil, err
	}
	// Le fasi da far avanzare dipendono dalla versione del processo: si leggono una volta per versione.
	pairs, err := todo.RequestTypeVersions(ctx, tx, actor.MemberID)
	if err != nil {
		return nil, err
	}
	var phases []string
	for _, x := range pairs {
		var ver *string
		if x.Version != "" {
			ver = &x.Version
		}
		ph, err := s.eng.AdvancePhasesOf(ctx, tx, x.Type, ver)
		if err != nil {
			return nil, err
		}
		for name := range ph {
			phases = append(phases, x.Version+":"+name)
		}
	}
	if len(phases) == 0 {
		return nil, nil
	}
	cands, err := todo.AdvanceCandidates(ctx, tx, actor.MemberID, phases)
	if err != nil {
		return nil, err
	}
	visible := make(map[string]*engine.Element, len(cands))
	var ids []string
	for _, c := range cands {
		el, err := s.eng.Get(ctx, tx, actor, c.ID)
		if err != nil {
			if forbiddenIsEmpty(err) == nil {
				continue
			}
			return nil, err
		}
		visible[c.ID] = el
		ids = append(ids, c.ID)
	}
	preview, err := s.req.WithRequestPreviews(ctx, tx, ids)
	if err != nil {
		return nil, err
	}
	var out []todoItem
	for _, c := range cands {
		el := visible[c.ID]
		if el == nil {
			continue
		}
		kind, st, err := s.eng.NextStep(preview, tx, actor, el)
		if err != nil {
			return nil, err
		}
		if st == nil || (kind == engine.AdvanceResubmit && (c.From == "" || strings.EqualFold(c.From, el.State))) {
			continue
		}
		ok, err := todo.StepIsMine(ctx, tx, actor.MemberID, el, kind, st)
		if err != nil {
			return nil, err
		}
		if !ok {
			continue
		}
		it := todoItem{Kind: kind, ID: el.ID, Key: el.Key, Title: el.Title, State: el.State, Step: stepOf(st)}
		if kind == engine.AdvanceStart {
			// Il progetto nato dalla richiesta è ancora da impostare: prima quello (todo_tasks.go).
			setup, err := todo.ProjectToSetUp(ctx, tx, el.ID)
			if err != nil {
				return nil, err
			}
			if setup != nil {
				it.Kind, it.Step = "project_setup", nil
				it.Context, it.ContextKey, it.ContextID = setup.Context, setup.ContextKey, setup.ContextID
			} else if prj, err := todo.ProjectOfRequest(ctx, tx, el.ID); err != nil {
				return nil, err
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
		out = append(out, it)
	}
	return out, nil
}

// ---------------------------------------------------------------------
// Progetti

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
		el, err := s.eng.Get(ctx, tx, actor, x.ID)
		if err != nil {
			if forbiddenIsEmpty(err) == nil {
				continue
			}
			return nil, err
		}
		steps, err := s.eng.ForwardSteps(ctx, tx, actor, el)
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

// ---------------------------------------------------------------------
// Test

func (s *Server) todoTests(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]todoItem, error) {
	if s.tm == nil || actor.MemberID == "" {
		return nil, nil
	}
	items, err := s.tm.Mine(ctx, tx, actor)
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

// ---------------------------------------------------------------------
// Sicurezza

func (s *Server) todoSecurity(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]todoItem, error) {
	if s.dso == nil || actor.MemberID == "" {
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
	mine, err := s.dso.ListVulns(ctx, tx, actor, devsecops.VulnFilter{Mine: true, Stage: "open", Limit: 150})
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
		l, err := s.dso.ListVulns(ctx, tx, actor, devsecops.VulnFilter{Team: team, Due: "overdue", Limit: 150})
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

// ---------------------------------------------------------------------
// Scadenze normative

func (s *Server) todoDeadlines(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]todoItem, error) {
	var out []todoItem
	if s.risk != nil && actor.Has(risk.PermIncident) {
		ns, err := s.risk.OpenNotifications(ctx, tx)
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
	if s.privacy != nil && actor.Has(rbac.PrivacyWrite) {
		bs, err := s.privacy.Breaches(ctx, tx, actor, false)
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
	q, err := deadlines.List(ctx, tx, actor, deadlines.Filter{Today: s.req.Now()})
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

// ---------------------------------------------------------------------
// Richieste dell'auditor

func (s *Server) todoAudit(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]todoItem, error) {
	if s.grc == nil {
		return nil, nil
	}
	reqs, err := s.grc.MyRequests(ctx, tx, actor)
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

// ---------------------------------------------------------------------
// Da rivedere e approvare: evidenze, documenti, BIA

// ownOrFallback: la coda del permesso va all'attore perché lo ha di suo, oppure perché amministra e
// nessuno lo ha di suo (allora fallback è la chiave dell'azione da mostrare).
// people sono le persone di «Chi fa cosa», lette una volta sola e solo per l'amministratore.
func ownOrFallback(actor engine.Actor, people []dutyHolder, perm, duty string) (ok bool, fallback string) {
	if hasOwn(actor, perm) {
		return true, ""
	}
	if !actorAdmin(actor) || !nobodyHasOwn(people, perm) {
		return false, ""
	}
	return true, duty
}

func (s *Server) todoChecks(ctx context.Context, tx pgx.Tx, actor engine.Actor, off map[string]bool) ([]todoItem, error) {
	var out []todoItem
	var people []dutyHolder
	if actorAdmin(actor) {
		// Azioni che nessuno, a parte l'amministratore, può fare nei moduli accesi: una voce sola.
		var err error
		if people, err = loadDutyHolders(ctx, tx); err != nil {
			return nil, err
		}
		items, err := dutiesCoverageOf(ctx, tx, off, people)
		if err != nil {
			return nil, err
		}
		if n := blockingGaps(items); n > 0 {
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
	if !off["knowledge"] && s.kb != nil {
		td, err := s.kb.ToDoOf(ctx, tx, actor, 150)
		if err != nil {
			return nil, err
		}
		// Un documento che aspetta la mia firma è già tra le «Decisioni»: qui non si ripete.
		decided := map[string]bool{}
		if len(td.Review) > 0 {
			inbox, err := s.approvals.Inbox(ctx, tx, actor)
			if err != nil {
				return nil, err
			}
			for _, it := range inbox {
				decided[it.ElementKey] = true
			}
		}
		// Un documento che ho mandato io in approvazione e che aspetta altri sta in «In attesa di altri»: qui no.
		if len(td.Review) > 0 && s.approvals != nil {
			asked, err := s.approvals.WaitingOn(ctx, tx, actor)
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

// ---------------------------------------------------------------------
// Da leggere e confermare

func (s *Server) todoReadings(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]todoItem, error) {
	if s.kb == nil {
		return nil, nil
	}
	td, err := s.kb.ToDoOf(ctx, tx, actor, todoLimit+1)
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
