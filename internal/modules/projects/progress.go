package projects

import (
	"context"
	"math"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/planning"
	"regia/internal/modules/projects/internal/projectsql"
	"regia/internal/platform/calendar"
	"regia/internal/platform/sqlval"
)

// setWorkPackageProgress dà al work package l'avanzamento dalla fonte della sua modalità: epic, attività pesate,
// richieste o deliverable del fornitore, valore dichiarato.
func setWorkPackageProgress(it *Item, acts0 []*Item, equal bool) {
	mode := sqlval.Deref(it.Mode)
	switch {
	case mode == ModeAgile && it.epicProgress != nil && it.epicProgress.Total > 0:
		it.Progress, it.ProgressFrom = it.epicProgress.Percent, "epics"
	case mode == ModeWaterfall && len(live(acts0)) > 0:
		acts := live(acts0)
		ws := make([]float64, len(acts))
		vs := make([]float64, len(acts))
		for j, a := range acts {
			ws[j] = valueOr(a.EffortDays, -1)
			vs[j] = a.Progress
		}
		it.Progress, it.ProgressFrom = weighted(vs, fillWeights(ws, equal)), "activities"
	case mode == ModeSupplier && it.claimProgress != nil:
		it.Progress, it.ProgressFrom = *it.claimProgress, "claims"
	case mode == ModeSupplier && it.DeliverablesAccepted > 0:
		it.Progress, it.ProgressFrom = float64(it.DeliverablesAccepted)*100/float64(it.Deliverables), "deliverables"
	case it.declared != nil:
		it.Progress, it.ProgressFrom = *it.declared, "declared"
	default:
		it.Progress, it.ProgressFrom = 0, "none"
	}
	it.Progress = round1(it.Progress)
}

// Avanzamento e numeri del progetto (projects.md §3, «Avanzamento e numeri del progetto»).
//
// Avanzamento di una voce:
//   - work package agile: story chiuse degli epic del team (create_epic); senza epic, la
//     percentuale dichiarata;
//   - work package a cascata: media delle attività pesata sulle stime (pari peso senza stime);
//     senza attività, la percentuale dichiarata;
//   - work package del fornitore: l'ultimo SAL accettato (percentuale complessiva, oppure importi
//     accettati sul valore del contratto); senza SAL, i deliverable accettati sul totale; poi la
//     percentuale dichiarata;
//   - attività: la percentuale dichiarata, storicizzata in ext_plan_progress;
//   - una voce chiusa vale 100, una annullata non conta.
//
// Avanzamento del progetto: media dei work package pesata sul peso impostato a mano, altrimenti
// sulla stima in giorni; un work package senza stima pesa quanto la media delle stime degli
// altri (1 se nessuno ha una stima). Con il metodo «equal» pesano tutti uguale.

func computeItemProgress(p *Plan) {
	activities := map[string][]*Item{}
	for i := range p.Items {
		it := &p.Items[i]
		if it.Kind == TypeActivity && it.ParentID != nil {
			activities[*it.ParentID] = append(activities[*it.ParentID], it)
		}
	}
	for i := range p.Items {
		it := &p.Items[i]
		switch {
		case it.StateCategory == "done":
			it.Progress, it.ProgressFrom = 100, "state"
		case it.StateCategory == "cancelled":
			it.Progress, it.ProgressFrom = 0, "state"
		case it.Kind == TypeMilestone:
			it.Progress, it.ProgressFrom = 0, "state"
		case it.Kind == TypeActivity:
			it.Progress, it.ProgressFrom = valueOr(it.declared, 0), "declared"
		}
	}
	for i := range p.Items {
		it := &p.Items[i]
		if it.Kind != TypeWorkPackage || it.StateCategory == "done" || it.StateCategory == "cancelled" {
			continue
		}
		setWorkPackageProgress(it, activities[it.ID], p.Method == "equal")
	}
}

func live(items []*Item) []*Item {
	out := items[:0:0]
	for _, it := range items {
		if it.StateCategory != "cancelled" {
			out = append(out, it)
		}
	}
	return out
}

func valueOr(v *float64, d float64) float64 {
	if v == nil {
		return d
	}
	return *v
}

// fillWeights sostituisce i pesi mancanti (< 0) con la media degli altri, o 1 se mancano tutti.
func fillWeights(ws []float64, equal bool) []float64 {
	out := make([]float64, len(ws))
	sum, n := 0.0, 0
	for _, w := range ws {
		if w > 0 {
			sum += w
			n++
		}
	}
	avg := 1.0
	if n > 0 {
		avg = sum / float64(n)
	}
	for i, w := range ws {
		switch {
		case equal:
			out[i] = 1
		case w > 0:
			out[i] = w
		default:
			out[i] = avg
		}
	}
	return out
}

func weighted(vs, ws []float64) float64 {
	num, den := 0.0, 0.0
	for i := range vs {
		num += vs[i] * ws[i]
		den += ws[i]
	}
	if den == 0 {
		return 0
	}
	return num / den
}

// wpWeights sono i pesi dei work package non annullati, nell'ordine di Items.
func wpWeights(p *Plan) ([]*Item, []float64) {
	var wps []*Item
	var ws []float64
	for i := range p.Items {
		it := &p.Items[i]
		if it.Kind != TypeWorkPackage || it.StateCategory == "cancelled" {
			continue
		}
		wps = append(wps, it)
		switch {
		case it.Weight != nil && *it.Weight > 0:
			ws = append(ws, *it.Weight)
		default:
			ws = append(ws, valueOr(it.EffortDays, -1))
		}
	}
	if p.Method == "equal" {
		return wps, fillWeights(ws, true)
	}
	// Il peso manuale vale come stima: la media si fa su tutti i pesi noti.
	return wps, fillWeights(ws, false)
}

// computePhases: inviluppo delle date e avanzamento pesato di ogni fase.
func computePhases(p *Plan) {
	for i := range p.Phases {
		ph := &p.Phases[i]
		var vs, ws []float64
		wps, weights := wpWeights(p)
		for j, it := range wps {
			if it.PhaseID != nil && *it.PhaseID == ph.ID {
				vs = append(vs, it.Progress)
				ws = append(ws, weights[j])
			}
		}
		ph.Progress = round1(weighted(vs, ws))
		for _, it := range p.Items {
			if it.PhaseID == nil || *it.PhaseID != ph.ID || it.Start == nil || it.StateCategory == "cancelled" {
				continue
			}
			if ph.Start == nil || *it.Start < *ph.Start {
				ph.Start = it.Start
			}
			if it.End != nil && (ph.End == nil || *it.End > *ph.End) {
				ph.End = it.End
			}
		}
	}
}

// Numbers sono i numeri del progetto, uguali ovunque (Panoramica, elenco, fatti, status report).
type Numbers struct {
	Progress float64 `json:"progress"`
	// Date di previsione (inviluppo delle voci), di baseline ed effettive.
	Start         *string `json:"start"`
	End           *string `json:"end"`
	BaselineStart *string `json:"baseline_start"`
	BaselineEnd   *string `json:"baseline_end"`
	// Baseline in vigore (numero) e scostamento della fine prevista da quella di baseline, in
	// giorni lavorativi e in percentuale della durata di baseline.
	Baseline     *int     `json:"baseline"`
	VarianceDays *int     `json:"variance_days"`
	VariancePct  *float64 `json:"variance_pct"`
	// Oltre le tolleranze: milestone (DaysLate è lo scostamento), fine del progetto e budget.
	Tolerance        Tolerance `json:"tolerance"`
	OverTolerance    []ItemRef `json:"over_tolerance"`
	EndOverTolerance bool      `json:"end_over_tolerance"`
	// BudgetVariancePct: costo previsto (o approvato) rispetto alla baseline, solo a chi vede il budget.
	BudgetVariancePct   *float64 `json:"budget_variance_pct"`
	BudgetOverTolerance bool     `json:"budget_over_tolerance"`
	ActualStart         *string  `json:"actual_start"`
	ActualEnd           *string  `json:"actual_end"`
	// Target e margine in giorni lavorativi (negativo = oltre la scadenza).
	Target     *string `json:"target"`
	TargetKind string  `json:"target_kind"`
	MarginDays *int    `json:"margin_days"`

	WorkPackages     int        `json:"work_packages"`
	WorkPackagesDone int        `json:"work_packages_done"`
	Milestones       int        `json:"milestones"`
	MilestonesDone   int        `json:"milestones_done"`
	ByMode           []ModeStat `json:"by_mode"`
	NextMilestone    *ItemRef   `json:"next_milestone"`
	Late             []ItemRef  `json:"late"`
	Blocked          []Blocked  `json:"blocked"`
	// Fornitori e componenti condivisi: SAL da accettare, deliverable consegnati da
	// accettare e conflitti con altri progetti sulla stessa applicazione.
	ClaimsPending int        `json:"claims_pending"`
	Conflicts     []Conflict `json:"conflicts"`
	// ExternalLate: dipendenze da milestone di altri progetti previste oltre la data che serve.
	ExternalLate []CrossDep `json:"external_late"`
	// Change request aperte e rischi collegati al progetto o alle sue richieste.
	OpenChangeRequests int       `json:"open_change_requests"`
	Risks              []ItemRef `json:"risks"`
	MissingRoles       []RoleRef `json:"missing_roles"`
	// Perimetro: work package e milestone nati dopo la baseline in vigore (ScopeAdded) e
	// quelli della baseline poi annullati o tolti dal piano (ScopeRemoved). Contano come scostamento.
	ScopeAdded   []ItemRef `json:"scope_added"`
	ScopeRemoved []ItemRef `json:"scope_removed"`
	// Budget del progetto: i budget del progetto e delle sue richieste, con consuntivo e
	// impegnato; nil per chi non lo vede. BudgetVisible dice se l'attore vede il budget, anche vuoto.
	Budget        *Budget `json:"budget"`
	BudgetVisible bool    `json:"budget_visible"`
	// SpendAhead: le percentuali del motivo spend_ahead (consumo del budget molto più avanti del lavoro).
	SpendAhead *SpendAhead `json:"spend_ahead,omitempty"`
	// Signal: green | amber | red | none (piano vuoto); Reasons sono i codici del perché.
	Signal  string   `json:"signal"`
	Reasons []string `json:"reasons"`
	// Quality: semaforo di qualità (green | amber | red | none) e i motivi (quality.go).
	Quality        string   `json:"quality"`
	QualityReasons []string `json:"quality_reasons"`
	// Coherence: ciò che non torna tra progetto, work package, richieste e date (consistency.go).
	// Solo nella Panoramica (Numbers); altrove resta vuoto.
	Coherence []Coherence `json:"coherence"`
}

// spendAheadPoints: di quanti punti il consumo del budget può superare l'avanzamento prima del giallo.
const spendAheadPoints = 25

// SpendAhead: percentuale di budget speso e di lavoro fatto, per dire il motivo con i numeri.
type SpendAhead struct {
	ConsumptionPct int `json:"consumption_pct"`
	ProgressPct    int `json:"progress_pct"`
}

// applySpendAhead: si è speso molto più di quanto il lavoro sia avanzato: giallo, mai rosso.
func applySpendAhead(n *Numbers) {
	if n.Budget == nil || n.Budget.ConsumptionPct == nil || *n.Budget.ConsumptionPct-n.Progress <= spendAheadPoints {
		return
	}
	n.Reasons = append(n.Reasons, "spend_ahead")
	n.SpendAhead = &SpendAhead{ConsumptionPct: int(math.Round(*n.Budget.ConsumptionPct)), ProgressPct: int(math.Round(n.Progress))}
	if n.Signal == "green" {
		n.Signal = "amber"
	}
}

// ModeStat: quanti work package per modo di consegna e il loro avanzamento.
type ModeStat struct {
	Mode     string  `json:"mode"`
	Count    int     `json:"count"`
	Progress float64 `json:"progress"`
}

// ItemRef è una voce citata dalla Panoramica.
type ItemRef struct {
	ID       string  `json:"id"`
	Key      string  `json:"key"`
	Title    string  `json:"title"`
	Kind     string  `json:"kind"`
	Date     *string `json:"date"`
	DaysLate int     `json:"days_late"`
	Team     *string `json:"team"`
	Progress float64 `json:"progress"`
	State    string  `json:"state"`
	// Restricted: voce che l'attore non può leggere (senza titolo né team).
	Restricted bool `json:"restricted,omitempty"`
	// Via: per un rischio, il riferimento del progetto o della richiesta a cui è collegato (serve a toglierlo).
	Via string `json:"via,omitempty"`
	// OwnLink: per un rischio, il collegamento al progetto l'ha messo l'attore (il project manager toglie solo i suoi).
	OwnLink bool `json:"own_link,omitempty"`
	// NoAccess: per un rischio, l'attore lo vede in breve ma non può aprirlo (lettura per modulo).
	NoAccess bool `json:"no_access,omitempty"`
}

// Blocked è una voce che aspetta un predecessore non chiuso (waiting) o che non rispetta
// una dipendenza (violated).
type Blocked struct {
	Item    ItemRef `json:"item"`
	WaitsOn ItemRef `json:"waits_on"`
	Reason  string  `json:"reason"` // waiting | violated
	Kind    string  `json:"dep_kind"`
}

// Budget è il budget del progetto: previsto (approvato), in lavorazione, impegnato,
// speso e previsione a finire, dai budget del progetto e delle richieste confluite. Solo aggregati,
// senza voci né tariffe.
type Budget struct {
	Currency      string `json:"currency"`
	ApprovedCents *int64 `json:"approved_cents"`
	// UnlockedCents: con il budget a tranche (tranche.go), quanto dell'approvato è sbloccato.
	UnlockedCents  *int64   `json:"unlocked_cents,omitempty"`
	PendingCents   *int64   `json:"pending_cents,omitempty"`
	SpentCents     int64    `json:"spent_cents"`
	CommittedCents int64    `json:"committed_cents"`
	ForecastCents  *int64   `json:"forecast_cents"`
	ConsumptionPct *float64 `json:"consumption_pct,omitempty"`
	// ExposurePct: (speso + impegnato) sul previsto; OverrunCents: di quanto insieme lo superano.
	ExposurePct  *float64 `json:"exposure_pct,omitempty"`
	OverrunCents *int64   `json:"overrun_cents,omitempty"`
	// Budgets: le versioni in vigore (non sostituite), del progetto e delle richieste.
	Budgets []BudgetRef `json:"budgets,omitempty"`
}

// BudgetRef è una versione di budget che concorre a quello del progetto.
type BudgetRef struct {
	ID         string `json:"id"`
	ElementKey string `json:"element_key"`
	FiscalYear string `json:"fiscal_year"`
	Kind       string `json:"kind"`
	Version    int    `json:"version"`
	Status     string `json:"status"`
	TotalCents int64  `json:"total_cents"`
}

func ref(it *Item) ItemRef {
	return ItemRef{ID: it.ID, Key: it.Key, Title: it.Title, Kind: it.Kind, Team: it.Team, Progress: it.Progress, State: it.State, Date: it.End, Restricted: it.Restricted}
}

func parse(s *string) *time.Time {
	if s == nil {
		return nil
	}
	t, err := calendar.Parse(*s)
	if err != nil {
		return nil
	}
	return &t
}

// progressByMode calcola il numero di work package, l'avanzamento complessivo (pesato) e quello per modalità di esecuzione.
func (n *Numbers) progressByMode(p *Plan) {
	wps, ws := wpWeights(p)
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
	n.Progress = round1(weighted(vs, ws))
	for _, m := range Modes {
		if bm := byMode[m]; bm != nil {
			n.ByMode = append(n.ByMode, ModeStat{Mode: m, Count: bm.n, Progress: round1(weighted(bm.vs, bm.ws))})
		}
	}
}

// noteMilestone conta una milestone, chiusa o aperta, e tiene la prossima milestone aperta.
func (n *Numbers) noteMilestone(it *Item) {
	if it.Kind == TypeMilestone {
		n.Milestones++
		if it.StateCategory == "done" {
			n.MilestonesDone++
		} else if it.End != nil && (n.NextMilestone == nil || *it.End < *n.NextMilestone.Date) {
			r := ref(it)
			n.NextMilestone = &r
		}
	}
}

// noteLate aggiunge ai ritardi i work package e le milestone scaduti e non chiusi.
func (n *Numbers) noteLate(it *Item, now time.Time, todayS string) {
	// In ritardo: work package e milestone scaduti e non chiusi.
	if (it.Kind == TypeWorkPackage || it.Kind == TypeMilestone) && it.StateCategory != "done" && it.End != nil && *it.End < todayS {
		r := ref(it)
		if d := parse(it.End); d != nil {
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
func (n *Numbers) scanItems(p *Plan, now time.Time, todayS string) {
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
		if d := parse(n.NextMilestone.Date); d != nil {
			n.NextMilestone.DaysLate = calendar.Late(*d, now)
		}
	}
	n.setActuals(started, ended, allDone)
	sort.SliceStable(n.Late, func(i, j int) bool { return n.Late[i].DaysLate > n.Late[j].DaysLate })
}

// addBlocked elenca le dipendenze che bloccano una voce: il predecessore non chiuso di chi doveva già partire e le date che violano una dipendenza.
func (n *Numbers) addBlocked(p *Plan, byID map[string]*Item, todayS string) {
	sch := planning.NewScheduler(p.tasks())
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
				n.Blocked = append(n.Blocked, Blocked{Item: ref(it), WaitsOn: ref(pred), Reason: "violated", Kind: d.Kind})
			case pred.StateCategory != "done" && it.Start != nil && *it.Start <= todayS && d.Kind != planning.DepSS:
				n.Blocked = append(n.Blocked, Blocked{Item: ref(it), WaitsOn: ref(pred), Reason: "waiting", Kind: d.Kind})
			}
		}
	}
}

// setMargin imposta scadenza e margine in giorni lavorativi rispetto alla fine del piano; dice se la scadenza è già passata senza date di piano.
func (n *Numbers) setMargin(p *Plan, now time.Time) bool {
	n.Target, n.TargetKind = p.Project.Target, p.Project.TargetKind
	if t, e := parse(n.Target), parse(n.End); t != nil && e != nil {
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
		if t := parse(n.Target); t != nil && t.Before(now) {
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
func (n *Numbers) setBaseline(p *Plan) {
	// Baseline: scostamento della fine e milestone oltre la tolleranza.
	if b := p.Baseline; b != nil {
		num := b.Number
		n.Baseline, n.BaselineStart, n.BaselineEnd = &num, b.Start, b.End
		if be, e := parse(b.End), parse(n.End); be != nil && e != nil {
			d := shift(*be, *e)
			n.VarianceDays = &d
			if bs := parse(b.Start); bs != nil {
				if dur := calendar.Workdays(*bs, *be); dur > 0 {
					pct := round1(float64(d) * 100 / float64(dur))
					n.VariancePct = &pct
				}
			}
			n.EndOverTolerance = d > p.Tolerance.Days
		}
		for i := range p.Items {
			it := &p.Items[i]
			if it.Kind != TypeMilestone || it.VarianceDays == nil || it.StateCategory == "done" || it.StateCategory == "cancelled" {
				continue
			}
			if *it.VarianceDays > p.Tolerance.Days {
				r := ref(it)
				r.DaysLate = *it.VarianceDays
				n.OverTolerance = append(n.OverTolerance, r)
			}
		}
		sort.SliceStable(n.OverTolerance, func(i, j int) bool { return n.OverTolerance[i].DaysLate > n.OverTolerance[j].DaysLate })
		n.ScopeAdded, n.ScopeRemoved = scopeChanges(p)
	}
}

// setSignal sceglie il semaforo del progetto (verde, ambra, rosso, nessuno) e i motivi.
func (n *Numbers) setSignal(p *Plan, pastTarget bool) {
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
			if l.Kind == TypeMilestone {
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

// computeNumbers calcola i numeri del piano già caricato: è l'unica funzione che li calcola.
func computeNumbers(p *Plan, now time.Time) Numbers {
	n := Numbers{Late: []ItemRef{}, Blocked: []Blocked{}, Risks: []ItemRef{}, MissingRoles: []RoleRef{}, ByMode: []ModeStat{}, Reasons: []string{}, Coherence: []Coherence{},
		OverTolerance: []ItemRef{}, Tolerance: p.Tolerance, Conflicts: []Conflict{}, ScopeAdded: []ItemRef{}, ScopeRemoved: []ItemRef{},
		ExternalLate: []CrossDep{}}
	for _, d := range p.External {
		if d.LateDays > 0 {
			n.ExternalLate = append(n.ExternalLate, d)
		}
	}
	n.progressByMode(p)
	byID := map[string]*Item{}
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
func (s *Service) Numbers(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*Numbers, *Plan, error) {
	el, err := s.project(ctx, tx, actor, ref)
	if err != nil {
		return nil, nil, err
	}
	p, err := s.loadPlan(ctx, tx, el)
	if err != nil {
		return nil, nil, err
	}
	if err := s.openGateBody(ctx, tx, actor, el, p); err != nil {
		return nil, nil, err
	}
	if err := s.limitPlan(ctx, tx, actor, p, nil); err != nil {
		return nil, nil, err
	}
	if p.CanEdit, err = canPlan(ctx, tx, actor, el.ID); err != nil {
		return nil, nil, err
	}
	n, err := s.numbersOf(ctx, tx, actor, p, true)
	if err != nil {
		return nil, nil, err
	}
	if n.Coherence, err = s.coherence(ctx, tx, p); err != nil {
		return nil, nil, err
	}
	return n, p, nil
}

// noteWaitingGate segnala sul semaforo un cancello ancora da approvare in un progetto avviato, ma solo se ci sono già parti accettate (di per sé un cancello da approvare è normale).
func (s *Service) noteWaitingGate(ctx context.Context, tx pgx.Tx, p *Plan, n *Numbers) error {
	if p.Project.StateCategory == "in_progress" {
		for _, phase := range p.Phases {
			if !phase.GateEnabled || phase.GateStatus == "approved" {
				continue
			}
			hold, err := s.gateHold(ctx, tx, p.Project.ID, p.Project.StateCategory)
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

// attachRisks legge i rischi del progetto, delle sue richieste e delle sue parti, li mostra in breve e segna quelli che chi guarda non può aprire.
func (s *Service) attachRisks(ctx context.Context, tx pgx.Tx, actor engine.Actor, queries *projectsql.Queries, p *Plan, n *Numbers, reqIDs []string) error {
	var err error
	// I rischi del progetto, delle sue richieste e delle sue parti (li collega chi segue la parte).
	riskScope := append([]string{p.Project.ID}, reqIDs...)
	for i := range p.Items {
		if p.Items[i].Kind == TypeWorkPackage {
			riskScope = append(riskScope, p.Items[i].ID)
		}
	}
	risks, err := queries.Risks(ctx, projectsql.RisksParams{Scope: riskScope, MemberID: sqlval.OptionalString(actor.MemberID)})
	if err != nil {
		return err
	}
	n.Risks = make([]ItemRef, 0, len(risks))
	for _, r := range risks {
		n.Risks = append(n.Risks, ItemRef{Kind: "risk", ID: r.KID, Key: sqlval.Deref(r.Ref), Title: r.Title, State: r.State, Via: sqlval.Deref(r.Via), OwnLink: r.OwnLink})
	}
	// I rischi del progetto si vedono in breve (chiave, titolo, stato) anche senza leggere il registro.
	if n.Risks, err = limitRefs(ctx, tx, s.reader(actor.Brief()), n.Risks); err != nil {
		return err
	}
	full := s.reader(actor)
	for i := range n.Risks {
		ok, err := full.can(ctx, tx, n.Risks[i].ID)
		if err != nil {
			return err
		}
		n.Risks[i].NoAccess = !ok
	}
	return nil
}

// attachBudgetNumbers aggiunge ai numeri il budget del progetto, se chi guarda può vederlo, con la quota sbloccata.
func (s *Service) attachBudgetNumbers(ctx context.Context, tx pgx.Tx, actor engine.Actor, p *Plan, n *Numbers, reqIDs []string) error {
	var err error
	proj := &engine.Element{ID: p.Project.ID}
	if n.BudgetVisible, err = s.budgetVisible(ctx, tx, actor, proj); err != nil {
		return err
	}
	if n.BudgetVisible {
		if n.Budget, err = s.Budget(ctx, tx, actor, p.Project.ID, reqIDs); err != nil {
			return err
		}
		if n.Budget != nil {
			if n.Budget.UnlockedCents, err = unlockedFor(ctx, tx, p.Project.ID, n.Budget.ApprovedCents); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *Service) numbersOf(ctx context.Context, tx pgx.Tx, actor engine.Actor, p *Plan, withBudget bool) (*Numbers, error) {
	n := computeNumbers(p, today())
	if err := s.noteWaitingGate(ctx, tx, p, &n); err != nil {
		return nil, err
	}
	queries := projectsql.New(tx)
	roles, err := queries.MissingRoles(ctx, &p.Project.ID)
	if err != nil {
		return nil, err
	}
	n.MissingRoles = make([]RoleRef, 0, len(roles))
	for _, r := range roles {
		n.MissingRoles = append(n.MissingRoles, RoleRef{Key: sqlval.Deref(r.Key), Name: r.Name})
	}
	if len(n.MissingRoles) > 0 {
		n.Reasons = append(n.Reasons, "missing_roles")
		if n.Signal == "green" {
			n.Signal = "amber"
		}
	}
	count, err := queries.OpenChanges(ctx, projectsql.OpenChangesParams{ParentID: &p.Project.ID, Key: TypeChangeRequest})
	if err != nil {
		return nil, err
	}
	n.OpenChangeRequests = int(count)
	reqIDs := make([]string, len(p.Project.Requests))
	for i, r := range p.Project.Requests {
		reqIDs[i] = r.ID
	}
	if err = s.attachRisks(ctx, tx, actor, queries, p, &n, reqIDs); err != nil {
		return nil, err
	}
	if withBudget && s.Budget != nil {
		if err = s.attachBudgetNumbers(ctx, tx, actor, p, &n, reqIDs); err != nil {
			return nil, err
		}
	}
	// Speso e impegnato oltre il previsto: rosso anche senza baseline e senza piano.
	if n.Budget != nil && n.Budget.OverrunCents != nil {
		n.Reasons = append(n.Reasons, "budget_overrun")
		n.Signal = "red"
	}
	applySpendAhead(&n)
	if n.Quality, n.QualityReasons, err = s.qualityOf(ctx, tx, p); err != nil {
		return nil, err
	}
	if p.Baseline != nil && n.Budget != nil {
		if pct := budgetVariance(p.Baseline.budget, n.Budget); pct != nil {
			n.BudgetVariancePct = pct
			if *pct > p.Tolerance.BudgetPct {
				n.BudgetOverTolerance = true
				n.Reasons = append(n.Reasons, "budget_over_tolerance")
				n.Signal = "red"
			}
		}
	}
	return &n, nil
}

// cost è il costo di riferimento: il forecast, altrimenti l'approvato.
func cost(b *Budget) *int64 {
	if b == nil {
		return nil
	}
	if b.ForecastCents != nil {
		return b.ForecastCents
	}
	return b.ApprovedCents
}

// budgetVariance: di quanto il costo previsto supera (o resta sotto) quello della baseline, in
// percentuale; nil se uno dei due manca, la valuta è diversa o la baseline è a zero.
func budgetVariance(base, cur *Budget) *float64 {
	b, c := cost(base), cost(cur)
	if b == nil || c == nil || *b <= 0 || base.Currency != cur.Currency {
		return nil
	}
	pct := round1(float64(*c-*b) * 100 / float64(*b))
	return &pct
}

// scopeChanges confronta il perimetro del piano con quello della baseline in vigore: work package
// e milestone nati dopo la baseline, e quelli della baseline annullati o tolti dal piano. Le
// attività restano fuori: sono il dettaglio di un work package a cascata, che il PM raffina. Per lo
// stesso motivo restano fuori le milestone interne a una parte (sotto un work package e non
// contrattuali): le fissa chi segue la parte e non cambiano il perimetro del progetto.
func scopeChanges(p *Plan) (added, removed []ItemRef) {
	added, removed = []ItemRef{}, []ItemRef{}
	if p.Baseline == nil {
		return
	}
	byID := map[string]*Item{}
	for i := range p.Items {
		it := &p.Items[i]
		byID[it.ID] = it
		if (it.Kind == TypeWorkPackage || it.Kind == TypeMilestone) && !it.InBaseline && it.StateCategory != "cancelled" && !innerMilestone(it) {
			added = append(added, ref(it))
		}
	}
	for _, bi := range p.Baseline.scope {
		if bi.Kind != TypeWorkPackage && bi.Kind != TypeMilestone {
			continue
		}
		it, ok := byID[bi.ID]
		switch {
		case ok && (it.StateCategory != "cancelled" || innerMilestone(it)):
			continue
		case ok:
			r := ref(it)
			r.Date = bi.End
			removed = append(removed, r)
		default:
			removed = append(removed, ItemRef{ID: bi.ID, Key: bi.Key, Title: bi.Title, Kind: bi.Kind, Date: bi.End, State: "removed", Restricted: bi.Restricted})
		}
	}
	return
}

// innerMilestone: una milestone interna a una parte, che non è un impegno verso l'esterno.
func innerMilestone(it *Item) bool {
	return it.Kind == TypeMilestone && it.ParentID != nil && !it.Contractual
}

// PlannedPct è l'avanzamento atteso alla data: per ogni work package con date, la parte di finestra
// già trascorsa (in giorni lavorativi), pesata come l'avanzamento del progetto. Serve al confronto
// «fatto contro atteso» dello status report; nil senza work package datati.
func PlannedPct(p *Plan, asOf time.Time) *float64 {
	wps, ws := wpWeights(p)
	var num, den float64
	for i, it := range wps {
		st, en := parse(it.Start), parse(it.End)
		if st == nil || en == nil {
			continue
		}
		den += ws[i]
		switch {
		case asOf.After(*en):
			num += ws[i]
		case !asOf.Before(*st):
			all := float64(calendar.Workdays(*st, *en))
			if all < 1 {
				all = 1
			}
			f := float64(calendar.Workdays(*st, asOf)) / all
			if f > 1 {
				f = 1
			}
			num += ws[i] * f
		}
	}
	if den == 0 {
		return nil
	}
	v := round1(num * 100 / den)
	return &v
}
