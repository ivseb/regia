package numbers

import (
	"context"
	"slices"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/planning"
	"regia/internal/modules/projects/core"
	"regia/internal/modules/projects/internal/projectsql"
	"regia/internal/modules/projects/plan"
	"regia/internal/platform/calendar"
	"regia/internal/platform/sqlval"
)

// progressByMode calcola il numero di work package, l'avanzamento complessivo (pesato) e quello per modalità di esecuzione.
func (n *Numbers) progressByMode(p *core.Plan) {
	wps, ws := plan.WpWeights(p)
	vs := make([]float64, len(wps))
	byMode := map[string]*struct {
		n      int
		vs, ws []float64
	}{}
	for i, it := range wps {
		vs[i] = it.Progress
		n.WorkPackages++
		if it.StateCategory == "done" {
			n.WorkPackagesDone++
		}
		m := sqlval.Deref(it.Mode)
		if byMode[m] == nil {
			byMode[m] = &struct {
				n      int
				vs, ws []float64
			}{}
		}
		bm := byMode[m]
		bm.n++
		bm.vs, bm.ws = append(bm.vs, it.Progress), append(bm.ws, ws[i])
	}
	n.Progress = plan.Round1(plan.Weighted(vs, ws))
	for _, m := range core.Modes {
		if bm := byMode[m]; bm != nil {
			n.ByMode = append(n.ByMode, ModeStat{Mode: m, Count: bm.n, Progress: plan.Round1(plan.Weighted(bm.vs, bm.ws))})
		}
	}
}

// noteMilestone conta una milestone, chiusa o aperta, e tiene la prossima milestone aperta.
func (n *Numbers) noteMilestone(it *core.Item) {
	if it.Kind == core.TypeMilestone {
		n.Milestones++
		if it.StateCategory == "done" {
			n.MilestonesDone++
		} else if it.End != nil && (n.NextMilestone == nil || *it.End < *n.NextMilestone.Date) {
			r := ItemRefOf(it)
			n.NextMilestone = &r
		}
	}
}

// noteLate aggiunge ai ritardi i work package e le milestone scaduti e non chiusi.
func (n *Numbers) noteLate(it *core.Item, now time.Time, todayS string) {
	// In ritardo: work package e milestone scaduti e non chiusi.
	if (it.Kind == core.TypeWorkPackage || it.Kind == core.TypeMilestone) && it.StateCategory != "done" && it.End != nil && *it.End < todayS {
		r := ItemRefOf(it)
		if d := plan.Parse(it.End); d != nil {
			r.DaysLate = calendar.Late(*d, now)
		}
		if r.DaysLate > 0 {
			n.Late = append(n.Late, r)
		}
	}
}

// setActuals imposta inizio e fine effettivi dalle date delle voci avviate e (se tutto è chiuso) concluse.
func (n *Numbers) setActuals(started, ended []string, allDone bool) {
	if len(started) > 0 {
		sort.Strings(started)
		n.ActualStart = &started[0]
	}
	if allDone && len(ended) > 0 {
		sort.Strings(ended)
		n.ActualEnd = &ended[len(ended)-1]
	}
}

// scanItems percorre le voci non annullate: date del piano, milestone, ritardi, conflitti, richieste in attesa e date
// effettive di inizio e fine.
func (n *Numbers) scanItems(p *core.Plan, now time.Time, todayS string) {
	var started, ended []string
	allDone := len(p.Items) > 0
	for i := range p.Items {
		it := &p.Items[i]
		if it.StateCategory == "cancelled" {
			continue
		}
		if it.Start != nil && (n.Start == nil || *it.Start < *n.Start) {
			n.Start = it.Start
		}
		if it.End != nil && (n.End == nil || *it.End > *n.End) {
			n.End = it.End
		}
		if it.StateCategory != "done" {
			allDone = false
		}
		n.ClaimsPending += it.ClaimsPending
		n.Conflicts = append(n.Conflicts, it.Conflicts...)
		if (it.StateCategory == "in_progress" || it.StateCategory == "done") && it.Start != nil {
			started = append(started, *it.Start)
		}
		if it.StateCategory == "done" && it.End != nil {
			ended = append(ended, *it.End)
		}
		n.noteMilestone(it)
		n.noteLate(it, now, todayS)
	}
	if n.NextMilestone != nil {
		if d := plan.Parse(n.NextMilestone.Date); d != nil {
			n.NextMilestone.DaysLate = calendar.Late(*d, now)
		}
	}
	n.setActuals(started, ended, allDone)
	sort.SliceStable(n.Late, func(i, j int) bool { return n.Late[i].DaysLate > n.Late[j].DaysLate })
}

// addBlocked elenca le dipendenze che bloccano una voce: il predecessore non chiuso di chi doveva già partire e le date che violano una dipendenza.
func (n *Numbers) addBlocked(p *core.Plan, byID map[string]*core.Item, todayS string) {
	sch := planning.NewScheduler(p.Tasks())
	for i := range p.Items {
		it := &p.Items[i]
		if it.StateCategory == "done" || it.StateCategory == "cancelled" {
			continue
		}
		violated := map[string]bool{}
		for _, id := range sch.Violated(it.ID) {
			violated[id] = true
		}
		for _, d := range it.Deps {
			pred, ok := byID[d.ID]
			if !ok || pred.StateCategory == "cancelled" {
				continue
			}
			switch {
			case violated[d.ID]:
				n.Blocked = append(n.Blocked, Blocked{Item: ItemRefOf(it), WaitsOn: ItemRefOf(pred), Reason: "violated", Kind: d.Kind})
			case pred.StateCategory != "done" && it.Start != nil && *it.Start <= todayS && d.Kind != planning.DepSS:
				n.Blocked = append(n.Blocked, Blocked{Item: ItemRefOf(it), WaitsOn: ItemRefOf(pred), Reason: "waiting", Kind: d.Kind})
			}
		}
	}
}

// setMargin imposta scadenza e margine in giorni lavorativi rispetto alla fine del piano; dice se la scadenza è già passata senza date di piano.
func (n *Numbers) setMargin(p *core.Plan, now time.Time) bool {
	n.Target, n.TargetKind = p.Project.Target, p.Project.TargetKind
	if t, e := plan.Parse(n.Target), plan.Parse(n.End); t != nil && e != nil {
		var m int
		if !e.After(*t) {
			m = calendar.Workdays(e.AddDate(0, 0, 1), *t)
		} else {
			m = -calendar.Workdays(t.AddDate(0, 0, 1), *e)
		}
		n.MarginDays = &m
	}
	// Scadenza già passata e nessuna fine di piano da confrontare: senza date di piano il
	// margine non si calcola, ma la scadenza è scaduta lo stesso. Il margine dice quanti giorni
	// lavorativi di ritardo rispetto a oggi.
	pastTarget := false
	if cat := p.Project.StateCategory; cat != "done" && cat != "cancelled" && n.MarginDays == nil {
		if t := plan.Parse(n.Target); t != nil && t.Before(now) {
			m := -calendar.Workdays(t.AddDate(0, 0, 1), now)
			if m == 0 {
				m = -1
			}
			n.MarginDays = &m
			pastTarget = true
		}
	}
	return pastTarget
}

// setBaseline calcola lo scostamento dalla baseline: fine, milestone oltre la tolleranza e ambito cambiato.
func (n *Numbers) setBaseline(p *core.Plan) {
	// Baseline: scostamento della fine e milestone oltre la tolleranza.
	if b := p.Baseline; b != nil {
		num := b.Number
		n.Baseline, n.BaselineStart, n.BaselineEnd = &num, b.Start, b.End
		if be, e := plan.Parse(b.End), plan.Parse(n.End); be != nil && e != nil {
			d := plan.Shift(*be, *e)
			n.VarianceDays = &d
			if bs := plan.Parse(b.Start); bs != nil {
				if dur := calendar.Workdays(*bs, *be); dur > 0 {
					pct := plan.Round1(float64(d) * 100 / float64(dur))
					n.VariancePct = &pct
				}
			}
			n.EndOverTolerance = d > p.Tolerance.Days
		}
		for i := range p.Items {
			it := &p.Items[i]
			if it.Kind != core.TypeMilestone || it.VarianceDays == nil || it.StateCategory == "done" || it.StateCategory == "cancelled" {
				continue
			}
			if *it.VarianceDays > p.Tolerance.Days {
				r := ItemRefOf(it)
				r.DaysLate = *it.VarianceDays
				n.OverTolerance = append(n.OverTolerance, r)
			}
		}
		sort.SliceStable(n.OverTolerance, func(i, j int) bool { return n.OverTolerance[i].DaysLate > n.OverTolerance[j].DaysLate })
		n.ScopeAdded, n.ScopeRemoved = ScopeChanges(p)
	}
}

// setSignal sceglie il semaforo del progetto (verde, ambra, rosso, nessuno) e i motivi.
func (n *Numbers) setSignal(p *core.Plan, pastTarget bool) {
	// Semaforo.
	switch {
	case len(p.Items) == 0:
		n.Signal = "none"
		if pastTarget {
			n.Reasons = append(n.Reasons, "past_target")
			n.Signal = "red"
		}
	default:
		n.Signal = "green"
		lateMilestone := false
		for _, l := range n.Late {
			if l.Kind == core.TypeMilestone {
				lateMilestone = true
			}
		}
		if lateMilestone {
			n.Reasons = append(n.Reasons, "milestone_late")
		}
		if n.MarginDays != nil && *n.MarginDays < 0 {
			n.Reasons = append(n.Reasons, "past_target")
		}
		if len(n.OverTolerance) > 0 || n.EndOverTolerance {
			n.Reasons = append(n.Reasons, "over_tolerance")
		}
		if len(n.Reasons) > 0 {
			n.Signal = "red"
		}
		amber := []string{}
		if len(n.Late) > 0 && !lateMilestone {
			amber = append(amber, "work_package_late")
		}
		if len(n.Blocked) > 0 {
			amber = append(amber, "blocked")
		}
		if len(n.ExternalLate) > 0 {
			amber = append(amber, "external_late")
		}
		if len(n.Conflicts) > 0 {
			amber = append(amber, "conflicts")
		}
		if len(n.ScopeAdded)+len(n.ScopeRemoved) > 0 {
			amber = append(amber, "scope_changed")
		}
		if n.Signal == "green" && len(amber) > 0 {
			n.Signal = "amber"
		}
		n.Reasons = append(n.Reasons, amber...)
	}
}

// ComputeNumbers calcola i numeri del piano già caricato: è l'unica funzione che li calcola.
func ComputeNumbers(p *core.Plan, now time.Time) Numbers {
	n := Numbers{Late: []core.ItemRef{}, Blocked: []Blocked{}, Risks: []core.ItemRef{}, MissingRoles: []core.RoleRef{}, ByMode: []ModeStat{}, Reasons: []string{}, Coherence: []plan.Coherence{},
		OverTolerance: []core.ItemRef{}, Tolerance: p.Tolerance, Conflicts: []core.Conflict{}, ScopeAdded: []core.ItemRef{}, ScopeRemoved: []core.ItemRef{},
		ExternalLate: []core.CrossDep{}}
	for _, d := range p.External {
		if d.LateDays > 0 {
			n.ExternalLate = append(n.ExternalLate, d)
		}
	}
	n.progressByMode(p)
	byID := map[string]*core.Item{}
	for i := range p.Items {
		byID[p.Items[i].ID] = &p.Items[i]
	}
	todayS := now.Format(time.DateOnly)
	n.scanItems(p, now, todayS)
	// Dipendenze bloccate: chi doveva già partire aspetta un predecessore non chiuso; chi ha date
	// che non rispettano una dipendenza (spostato senza cascata).
	n.addBlocked(p, byID, todayS)
	pastTarget := n.setMargin(p, now)
	n.setBaseline(p)
	n.setSignal(p, pastTarget)
	return n
}

// Numbers calcola i numeri del progetto: piano, ruoli obbligatori mancanti, change request
// aperte, rischi collegati e budget delle richieste.
func (s *Service) Numbers(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*Numbers, *core.Plan, error) {
	el, err := s.Project(ctx, tx, actor, ref)
	if err != nil {
		return nil, nil, err
	}
	p, err := s.LoadPlan(ctx, tx, el)
	if err != nil {
		return nil, nil, err
	}
	if err := s.OpenGateBody(ctx, tx, actor, el, p); err != nil {
		return nil, nil, err
	}
	if err := s.LimitPlan(ctx, tx, actor, p, nil); err != nil {
		return nil, nil, err
	}
	if p.CanEdit, err = core.CanPlan(ctx, tx, actor, el.ID); err != nil {
		return nil, nil, err
	}
	n, err := s.NumbersOf(ctx, tx, actor, p, true)
	if err != nil {
		return nil, nil, err
	}
	if n.Coherence, err = s.Coherence(ctx, tx, p); err != nil {
		return nil, nil, err
	}
	return n, p, nil
}

// noteWaitingGate segnala sul semaforo un cancello ancora da approvare in un progetto avviato, ma solo se ci sono già parti accettate (di per sé un cancello da approvare è normale).
func (s *Service) noteWaitingGate(ctx context.Context, tx pgx.Tx, p *core.Plan, n *Numbers) error {
	if p.Project.StateCategory == "in_progress" {
		for _, phase := range p.Phases {
			if !phase.GateEnabled || phase.GateStatus == "approved" {
				continue
			}
			hold, err := s.GateHold(ctx, tx, p.Project.ID, p.Project.StateCategory)
			if err != nil {
				return err
			}
			if hold.Accepted > 0 {
				n.Reasons = append(n.Reasons, "waiting_gate")
				if n.Signal == "green" {
					n.Signal = "amber"
				}
			}
			break
		}
	}
	return nil
}

// attachRisks legge i rischi dei progetti, delle loro richieste e delle loro parti (li collega chi segue la parte), li
// mostra in breve e segna quelli che chi guarda non può aprire.
func (s *Service) attachRisks(ctx context.Context, tx pgx.Tx, actor engine.Actor, plans []*core.Plan, out map[string]*Numbers) error {
	arg := projectsql.RisksParams{MemberID: sqlval.OptionalString(actor.MemberID)}
	for _, p := range plans {
		scope := append([]string{p.Project.ID}, requestIDs(p)...)
		for i := range p.Items {
			if p.Items[i].Kind == core.TypeWorkPackage {
				scope = append(scope, p.Items[i].ID)
			}
		}
		for _, id := range scope {
			arg.ScopeIds, arg.ProjectIds = append(arg.ScopeIds, id), append(arg.ProjectIds, p.Project.ID)
		}
	}
	risks, err := projectsql.New(tx).Risks(ctx, arg)
	if err != nil {
		return err
	}
	ids := make([]string, len(risks))
	for i, r := range risks {
		ids[i] = r.ID
		n := out[r.ProjectID]
		n.Risks = append(n.Risks, core.ItemRef{Kind: "risk", ID: r.ID, Key: sqlval.Deref(r.Ref), Title: r.Title, State: r.State, Via: sqlval.Deref(r.Via), OwnLink: r.OwnLink})
	}
	// I rischi del progetto si vedono in breve (chiave, titolo, stato) anche senza leggere il registro.
	brief, full := s.Reader(actor.Brief()), s.Reader(actor)
	for _, r := range []*core.Reader{brief, full} {
		if err := r.Load(ctx, tx, ids); err != nil {
			return err
		}
	}
	for _, n := range out {
		if n.Risks, err = core.LimitRefs(ctx, tx, brief, n.Risks); err != nil {
			return err
		}
		for i := range n.Risks {
			ok, err := full.Can(ctx, tx, n.Risks[i].ID)
			if err != nil {
				return err
			}
			n.Risks[i].NoAccess = !ok
		}
	}
	return nil
}

func requestIDs(p *core.Plan) []string {
	ids := make([]string, len(p.Project.Requests))
	for i, r := range p.Project.Requests {
		ids[i] = r.ID
	}
	return ids
}

// attachBudgets aggiunge ai numeri il budget dei progetti di cui chi guarda può vederlo, con la quota sbloccata.
func (s *Service) attachBudgets(ctx context.Context, tx pgx.Tx, actor engine.Actor, plans []*core.Plan, out map[string]*Numbers) error {
	ids := make([]string, len(plans))
	requests := make(map[string][]string, len(plans))
	for i, p := range plans {
		ids[i] = p.Project.ID
		requests[p.Project.ID] = p.Project.BudgetRequestIDs()
	}
	visible, err := s.BudgetVisibleAmong(ctx, tx, actor, ids)
	if err != nil || len(visible) == 0 {
		return err
	}
	asked := make(map[string][]string, len(visible))
	for _, id := range visible {
		out[id].BudgetVisible = true
		asked[id] = requests[id]
	}
	budgets, err := s.Budget(ctx, tx, actor, asked)
	if err != nil {
		return err
	}
	approved := make(map[string]*int64, len(budgets))
	for id, b := range budgets {
		approved[id] = b.ApprovedCents
	}
	unlocked, err := plan.UnlockedForEach(ctx, tx, approved)
	if err != nil {
		return err
	}
	for id, b := range budgets {
		b.UnlockedCents = unlocked[id]
		out[id].Budget = b
	}
	return nil
}

// attachRoles aggiunge ai numeri i ruoli obbligatori scoperti e le change request aperte.
func attachRoles(ctx context.Context, tx pgx.Tx, ids []string, out map[string]*Numbers) error {
	queries := projectsql.New(tx)
	roles, err := queries.MissingRoles(ctx, ids)
	if err != nil {
		return err
	}
	for _, r := range roles {
		n := out[r.ProjectID]
		n.MissingRoles = append(n.MissingRoles, core.RoleRef{Key: sqlval.Deref(r.Key), Name: r.Name})
	}
	changes, err := queries.OpenChanges(ctx, projectsql.OpenChangesParams{ProjectIds: ids, TypeKey: core.TypeChangeRequest})
	if err != nil {
		return err
	}
	for _, c := range changes {
		out[c.ProjectID].OpenChangeRequests = int(c.Open)
	}
	return nil
}

// NumbersOf calcola i numeri del piano già caricato; con withBudget aggiunge il budget e gli scostamenti che dipendono dai permessi dell'attore.
func (s *Service) NumbersOf(ctx context.Context, tx pgx.Tx, actor engine.Actor, p *core.Plan, withBudget bool) (*Numbers, error) {
	list, err := s.NumbersOfEach(ctx, tx, actor, []*core.Plan{p}, withBudget)
	if err != nil {
		return nil, err
	}
	return list[0], nil
}

// NumbersOfEach è NumbersOf per più piani, nello stesso ordine: ciò che sta nel database si legge una volta per tutti.
func (s *Service) NumbersOfEach(ctx context.Context, tx pgx.Tx, actor engine.Actor, plans []*core.Plan, withBudget bool) ([]*Numbers, error) {
	if len(plans) == 0 {
		return nil, nil
	}
	ids, list, byID := make([]string, len(plans)), make([]*Numbers, len(plans)), make(map[string]*Numbers, len(plans))
	for i, p := range plans {
		n := ComputeNumbers(p, plan.Today())
		if err := s.noteWaitingGate(ctx, tx, p, &n); err != nil {
			return nil, err
		}
		ids[i], list[i], byID[p.Project.ID] = p.Project.ID, &n, &n
	}
	if err := attachRoles(ctx, tx, ids, byID); err != nil {
		return nil, err
	}
	if err := s.attachRisks(ctx, tx, actor, plans, byID); err != nil {
		return nil, err
	}
	if withBudget && s.Budget != nil {
		if err := s.attachBudgets(ctx, tx, actor, plans, byID); err != nil {
			return nil, err
		}
	}
	if err := s.attachPlanMoney(ctx, tx, actor, plans, byID); err != nil {
		return nil, err
	}
	if err := attachQuality(ctx, tx, plans, byID); err != nil {
		return nil, err
	}
	for i, p := range plans {
		list[i].finish(p)
	}
	return list, nil
}

// finish completa semaforo e motivi con ciò che non viene dal piano: ruoli scoperti, budget e scostamento dalla baseline.
func (n *Numbers) finish(p *core.Plan) {
	if len(n.MissingRoles) > 0 {
		n.Reasons = append(n.Reasons, "missing_roles")
		if n.Signal == "green" {
			n.Signal = "amber"
		}
	}
	// Speso e impegnato oltre il previsto: rosso anche senza baseline e senza piano.
	if n.Budget != nil && n.Budget.OverrunCents != nil {
		n.Reasons = append(n.Reasons, "budget_overrun")
		n.Signal = "red"
	}
	ApplySpendAhead(n)
	n.notePlanMoney()
	if p.Baseline != nil && n.Budget != nil {
		if pct := BudgetVariance(p.Baseline.Budget, n.Budget); pct != nil {
			n.BudgetVariancePct = pct
			if *pct > p.Tolerance.BudgetPct {
				n.BudgetOverTolerance = true
				n.Reasons = append(n.Reasons, "budget_over_tolerance")
				n.Signal = "red"
			}
		}
	}
}

// ScopeChanges confronta il perimetro del piano con quello della baseline in vigore: work package
// e milestone nati dopo la baseline, e quelli della baseline annullati o tolti dal piano. Le
// attività restano fuori: sono il dettaglio di un work package a cascata, che il PM raffina. Per lo
// stesso motivo restano fuori le milestone interne a una parte (sotto un work package e non
// contrattuali): le fissa chi segue la parte e non cambiano il perimetro del progetto.
func ScopeChanges(p *core.Plan) (added, removed []core.ItemRef) {
	added, removed = []core.ItemRef{}, []core.ItemRef{}
	if p.Baseline == nil {
		return
	}
	byID := map[string]*core.Item{}
	for i := range p.Items {
		it := &p.Items[i]
		byID[it.ID] = it
		if (it.Kind == core.TypeWorkPackage || it.Kind == core.TypeMilestone) && !it.InBaseline && it.StateCategory != "cancelled" && !innerMilestone(it) {
			added = append(added, ItemRefOf(it))
		}
	}
	for _, bi := range p.Baseline.Scope {
		if bi.Kind != core.TypeWorkPackage && bi.Kind != core.TypeMilestone {
			continue
		}
		it, ok := byID[bi.ID]
		switch {
		case ok && (it.StateCategory != "cancelled" || innerMilestone(it)):
			continue
		case ok:
			r := ItemRefOf(it)
			r.Date = bi.End
			removed = append(removed, r)
		default:
			removed = append(removed, core.ItemRef{ID: bi.ID, Key: bi.Key, Title: bi.Title, Kind: bi.Kind, Date: bi.End, State: "removed", Restricted: bi.Restricted})
		}
	}
	return
}

// Committed dice se la voce è un impegno della baseline in vigore: toglierla cambia il perimetro approvato.
func Committed(p *core.Plan, id string) bool {
	if p.Baseline == nil || !slices.ContainsFunc(p.Baseline.Scope, func(b core.BaselineItem) bool { return b.ID == id }) {
		return false
	}
	i := slices.IndexFunc(p.Items, func(it core.Item) bool { return it.ID == id })
	return i >= 0 && p.Items[i].StateCategory != "cancelled" && !innerMilestone(&p.Items[i])
}

// innerMilestone: una milestone interna a una parte, che non è un impegno verso l'esterno.
func innerMilestone(it *core.Item) bool {
	return it.Kind == core.TypeMilestone && it.ParentID != nil && !it.Contractual
}
