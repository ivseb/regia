package finance

import (
	"context"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/finance/internal/allocsql"
	"regia/internal/platform/sqlval"
)

// Il budget scritto dentro la richiesta: quanto costa, per che cosa e da quale area vengono i soldi. Lo scrive chi segue la
// finanza oppure chi fa la richiesta; chi lo approva non cambia.

// RequestSheet è ciò che serve a scrivere e a leggere il budget di una richiesta in un esercizio.
type RequestSheet struct {
	Currency     string `json:"currency"`
	FiscalYearID string `json:"fiscal_year_id"` // vuoto: non c'è ancora un esercizio aperto
	FiscalYear   string `json:"fiscal_year"`
	// Years: gli esercizi tra cui scegliere, dal primo all'ultimo.
	Years   []SheetYear `json:"years"`
	CanEdit bool        `json:"can_edit"`
	// Budget: la versione che si sta scrivendo o decidendo, altrimenti quella approvata; nullo se non c'è ancora niente.
	Budget *Budget `json:"budget"`
	// ApprovedCents: il budget approvato in vigore, che una revisione sostituirebbe.
	ApprovedCents *int64 `json:"approved_cents"`
	// ReleasedCents: quanto era approvato ed è tornato libero perché il lavoro è stato annullato; nullo se c'è un budget.
	ReleasedCents *int64        `json:"released_cents"`
	Categories    []SheetChoice `json:"categories"`
	// Areas: le aree da cui possono venire i soldi; solo per chi scrive il budget o vede la finanza. AreaID è quella del budget
	// o, se non è ancora scelta, quella proposta.
	Areas  []SheetArea `json:"areas"`
	AreaID string      `json:"area_id"`
	// NoArea: perché non c'è un'area proposta: no_unit (la richiesta non dice da quale reparto parte) o no_node (né il
	// reparto né chi gli sta sopra ha un budget nell'esercizio).
	NoArea string `json:"no_area"`
	// Waiting: la campagna che tiene ferma l'approvazione; il budget si scrive e resta in bozza. Se la gara è per un fondo
	// vale solo quando paga quel fondo.
	Waiting *Waiting `json:"waiting"`
	// Decided: quanto ha deciso la campagna chiusa dell'anno, finché il budget si scrive o si decide.
	Decided *Decided `json:"decided"`
	// EstimateCents: quanto costa secondo la stima, finché il budget non è scritto; serve a proporre chi paga.
	EstimateCents int64 `json:"estimate_cents"`
	// LaterYears: i nomi degli esercizi dopo quello del budget, dal primo.
	LaterYears []string `json:"later_years"`
}

// SheetYear è un esercizio tra cui scegliere; PeriodID è il suo primo periodo ancora aperto, vuoto se non ne ha.
type SheetYear struct {
	SheetChoice
	PeriodID string `json:"period_id"`
}

// SheetChoice è una voce di un elenco da cui scegliere.
type SheetChoice struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// SheetArea è un'area da cui possono venire i soldi, con ciò che ne resta per questa richiesta.
type SheetArea struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Kind: unit | fund | element; un fondo si propone per ciò che costa più di ProposeOverCents.
	Kind             string `json:"kind"`
	FundID           string `json:"fund_id"`
	ProposeOverCents *int64 `json:"propose_over_cents"`
	PeriodID         string `json:"period_id"`
	Period           string `json:"period"`
	// StartDate ed EndDate: i mesi del periodo; una voce di un altro mese non pesa su quest'area.
	StartDate      string `json:"start_date"`
	EndDate        string `json:"end_date"`
	Proposed       bool   `json:"proposed"`
	Own            bool   `json:"own"` // l'area della richiesta: paga se il lavoro non va su un fondo
	AllocatedCents int64  `json:"allocated_cents"`
	// DividedCents: quanto l'area ha già diviso tra i suoi reparti.
	DividedCents int64 `json:"divided_cents"`
	// TakenCents: quanto hanno già preso gli altri lavori (approvato, o di più se hanno speso di più); Taken dice quali.
	TakenCents int64       `json:"taken_cents"`
	Taken      []SheetWork `json:"taken"`
	// PromisedCents: già promesso per quest'anno a lavori degli anni prima.
	PromisedCents int64 `json:"promised_cents"`
	// PendingCents: chiesto da altre richieste e non ancora deciso.
	PendingCents int64 `json:"pending_cents"`
	// AskedCents: altri soldi già chiesti per l'area, in attesa di risposta; AskWho è chi risponde (vuoto = la finanza).
	AskedCents int64  `json:"asked_cents"`
	AskWho     string `json:"ask_who"`
}

// SheetWork è un lavoro che usa già i soldi dell'area.
type SheetWork struct {
	Key        string `json:"key"`
	Title      string `json:"title"`
	Restricted bool   `json:"restricted,omitempty"`
	Cents      int64  `json:"cents"`
}

// Che cosa fare dopo aver salvato il budget di una richiesta.
const (
	sheetSave = "save" // resta in bozza
	sheetSend = "send" // va in approvazione
	sheetAsk  = "ask"  // resta in bozza e si chiede per l'area ciò che manca
)

// SheetInput è il budget di una richiesta come lo si scrive nella sua pagina.
type SheetInput struct {
	FiscalYearID string `json:"fiscal_year_id"`
	// AllocationID: l'area scelta; nullo = resta com'è o, per un budget nuovo, quella proposta.
	AllocationID *string     `json:"allocation_id"`
	Lines        []SheetLine `json:"lines"`
	Action       string      `json:"action"` // save (di partenza) | send | ask
	// Reason: con «ask», il perché che legge chi decide.
	Reason string `json:"reason"`
}

// SheetLine è una voce del budget. ID indica una voce che c'era già: mese, centro di costo e fonte restano i suoi.
type SheetLine struct {
	ID          string        `json:"id"`
	CategoryID  string        `json:"cost_category_id"`
	AmountCents int64         `json:"amount_cents"`
	Note        string        `json:"note"`
	Later       []LaterAmount `json:"later"`
}

// canWriteBudget: chi segue la finanza scrive ogni budget; quello di una richiesta lo scrive anche chi la fa, cioè chi l'ha
// aperta (finché non è conclusa) e chi ha sulla richiesta un ruolo che ne scrive i dati. Poter modificare gli elementi
// dell'organizzazione non basta: qui si chiedono soldi.
func (s *Service) canWriteBudget(ctx context.Context, tx pgx.Tx, a engine.Actor, el *engine.Element) (bool, error) {
	if CanGovern(a) {
		return true, nil
	}
	if el.TypeKey != requestType || el.StateCategory == "cancelled" {
		return false, nil
	}
	if a.MemberID != "" && sqlval.Deref(el.ReporterID) == a.MemberID && el.StateCategory != "done" {
		return true, nil
	}
	return engine.HasRoleWith(ctx, tx, el.ID, a.MemberID, engine.CapEditsDemand)
}

func (s *Service) requireBudgetWrite(ctx context.Context, tx pgx.Tx, a engine.Actor, el *engine.Element) error {
	ok, err := s.canWriteBudget(ctx, tx, a, el)
	if err != nil {
		return err
	}
	if !ok {
		return engine.ErrForbidden
	}
	return nil
}

// RequestSheetOf legge il budget di una richiesta nell'esercizio indicato (vuoto = quello di cui si sta parlando).
func (s *Service) RequestSheetOf(ctx context.Context, tx pgx.Tx, a engine.Actor, ref, fyID string) (*RequestSheet, error) {
	el, err := s.eng.Get(ctx, tx, a, ref)
	if err != nil {
		return nil, err
	}
	can, err := s.canWriteBudget(ctx, tx, a, el)
	if err != nil {
		return nil, err
	}
	// Il budget di un progetto lo vede chi lo decide il modulo dei progetti: qui passa solo chi ci lavora con la finanza.
	if el.TypeKey != requestType && !can && !CanRead(a) {
		return nil, engine.ErrForbidden
	}
	var out *RequestSheet
	err = WithFinance(ctx, tx, func() (err error) {
		out, err = s.requestSheet(ctx, tx, a, el, fyID, can)
		return err
	})
	return out, err
}

func (s *Service) requestSheet(ctx context.Context, tx pgx.Tx, a engine.Actor, el *engine.Element, fyID string, can bool) (*RequestSheet, error) {
	base, err := BaseCurrency(ctx, tx)
	if err != nil {
		return nil, err
	}
	out := &RequestSheet{Currency: base, Years: []SheetYear{}, Categories: []SheetChoice{}, Areas: []SheetArea{}, LaterYears: []string{}}
	if fyID == "" {
		if fyID, err = allocsql.New(tx).RequestBudgetYear(ctx, el.ID); err != nil {
			return nil, err
		}
	}
	if err := s.sheetYears(ctx, tx, out, fyID, can && el.StateCategory != "cancelled"); err != nil {
		return nil, err
	}
	if fyID != "" && out.FiscalYearID == "" {
		return nil, engine.NotFound("fiscal_year_id", "fiscal_year", "esercizio inesistente")
	}
	if fyID == "" {
		return out, nil
	}
	if err := s.sheetBudget(ctx, tx, a, el, out); err != nil {
		return nil, err
	}
	if out.EstimateCents, err = costOrEstimate(ctx, allocsql.New(tx), el.ID, 0); err != nil {
		return nil, err
	}
	if out.LaterYears, err = allocsql.New(tx).LaterYearNames(ctx, out.FiscalYearID); err != nil {
		return nil, err
	}
	kind, status := "requested", "draft"
	if out.Budget != nil {
		kind, status = out.Budget.Kind, out.Budget.Status
	}
	if out.Decided, err = s.decided(ctx, tx, kind, status, el.ID, out.FiscalYearID); err != nil {
		return nil, err
	}
	if status == "draft" {
		if out.Waiting, err = s.waiting(ctx, tx, kind, el.ID, out.FiscalYearID); err != nil {
			return nil, err
		}
	}
	cats, err := s.Categories(ctx, tx)
	if err != nil {
		return nil, err
	}
	for _, c := range cats {
		if c.Active {
			out.Categories = append(out.Categories, SheetChoice{c.ID, c.Name})
		}
	}
	if can || CanRead(a) {
		err = s.sheetAreas(ctx, tx, a, el, out)
	}
	return out, err
}

// sheetYears elenca gli esercizi tra cui scegliere e segna quello indicato.
func (s *Service) sheetYears(ctx context.Context, tx pgx.Tx, out *RequestSheet, fyID string, can bool) error {
	years, err := s.FiscalYears(ctx, tx)
	if err != nil {
		return err
	}
	periods, err := s.Periods(ctx, tx, "")
	if err != nil {
		return err
	}
	first := map[string]string{}
	for _, p := range periods {
		if first[p.FiscalYearID] == "" && p.Status != "closed" {
			first[p.FiscalYearID] = p.ID
		}
	}
	slices.SortFunc(years, func(x, y FiscalYear) int { return strings.Compare(x.Start, y.Start) })
	for _, y := range years {
		if y.ID == fyID {
			out.FiscalYearID, out.FiscalYear, out.CanEdit = y.ID, y.Name, can && y.Status != "closed"
		}
		if y.ID == fyID || y.Status != "closed" {
			out.Years = append(out.Years, SheetYear{SheetChoice{y.ID, y.Name}, first[y.ID]})
		}
	}
	return nil
}

// sheetBudget mette la versione in lavorazione, o quella approvata, e quanto è approvato oggi.
func (s *Service) sheetBudget(ctx context.Context, tx pgx.Tx, a engine.Actor, el *engine.Element, out *RequestSheet) error {
	list, err := s.Budgets(ctx, tx, BudgetFilter{ElementID: el.ID, FiscalYearID: out.FiscalYearID})
	if err != nil {
		return err
	}
	id := ""
	for _, b := range list {
		if b.Kind == "forecast" || b.Status == "superseded" {
			continue
		}
		if b.Status == "released" {
			out.ReleasedCents = &b.EffectiveCents
			continue
		}
		if b.Status == "approved" {
			total := b.EffectiveCents
			out.ApprovedCents = &total
		}
		if id == "" || b.Status != "approved" {
			id = b.ID
		}
	}
	if id != "" {
		out.ReleasedCents = nil
		out.Budget, err = s.Budget(ctx, tx, a, id)
	}
	return err
}

// sheetAreas elenca le aree da cui possono venire i soldi, con ciò che ne resta.
func (s *Service) sheetAreas(ctx context.Context, tx pgx.Tx, a engine.Actor, el *engine.Element, out *RequestSheet) error {
	q := allocsql.New(tx)
	budgetID, linked := "", ""
	if out.Budget != nil {
		budgetID, linked = out.Budget.ID, sqlval.Deref(out.Budget.AllocationID)
	}
	rows, err := q.ElementAllocationOptions(ctx, allocsql.ElementAllocationOptionsParams{ElementID: el.ID, FiscalYear: out.FiscalYearID,
		BudgetID: budgetID, LinkedID: linked, AllUnits: CanGovern(a)})
	if err != nil {
		return err
	}
	work, err := q.WorkOfElement(ctx, el.ID)
	if err != nil {
		return err
	}
	cost := out.EstimateCents
	if out.Budget != nil && out.Budget.TotalCents+out.Budget.LaterCents > 0 {
		cost = out.Budget.TotalCents + out.Budget.LaterCents
	}
	periods := map[string]map[string]*Node{}
	for _, o := range allocationOptionItems(rows, cost) {
		nodes := periods[o.PeriodID]
		if nodes == nil {
			if nodes, err = s.periodNodes(ctx, tx, o.PeriodID); err != nil {
				return err
			}
			periods[o.PeriodID] = nodes
		}
		area := SheetArea{ID: o.ID, Name: o.Label, Kind: o.Kind, FundID: o.FundID, ProposeOverCents: o.ProposeOver, PeriodID: o.PeriodID, Period: o.Period, StartDate: o.StartDate, EndDate: o.EndDate, Proposed: o.Proposed, Own: o.Own,
			AllocatedCents: o.Allocated, DividedCents: o.Distributed, PendingCents: o.Pending}
		if area.Name == "" {
			area.Name = el.Title // soldi messi da parte proprio per questa richiesta, non di un reparto
		}
		n := nodes[o.ID]
		area.TakenCents, area.PromisedCents = o.Others+n.overspent(work, el.ID), n.ownPromised
		if area.Taken, err = s.sheetWorks(ctx, q, n, out.FiscalYearID, out.Currency, work, el.ID); err != nil {
			return err
		}
		if err := s.sheetAsk(ctx, tx, a, nodes, n, &area); err != nil {
			return err
		}
		out.Areas = append(out.Areas, area)
		if o.Proposed && out.AreaID == "" {
			out.AreaID = o.ID
		}
	}
	if out.Budget != nil && out.Budget.Status != "draft" || linked != "" {
		out.AreaID = linked
	}
	if out.AreaID == "" {
		out.NoArea, err = noProposalReason(ctx, q, el.ID, "", nil)
	}
	return err
}

// sheetWorks dice quali altri lavori usano i soldi dell'area, dal più grande.
func (s *Service) sheetWorks(ctx context.Context, q *allocsql.Queries, n *Node, fyID, currency, work, elementID string) ([]SheetWork, error) {
	out, ids := []SheetWork{}, []string{}
	for id, w := range n.works {
		if id != work && id != elementID && w.used() > 0 {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return out, nil
	}
	cards, err := q.WorkCards(ctx, allocsql.WorkCardsParams{Works: ids, FiscalYearID: fyID, Currency: currency})
	if err != nil {
		return nil, err
	}
	for _, c := range cards {
		out = append(out, SheetWork{Key: c.ElementKey, Title: c.ElementTitle, Restricted: c.Restricted, Cents: n.works[c.Work].used()})
	}
	slices.SortStableFunc(out, func(x, y SheetWork) int { return int(min(max(y.Cents-x.Cents, -1), 1)) })
	return out, nil
}

// sheetAsk dice a chi si chiedono altri soldi per l'area e quanti ne sono già stati chiesti.
func (s *Service) sheetAsk(ctx context.Context, tx pgx.Tx, a engine.Actor, nodes map[string]*Node, n *Node, area *SheetArea) error {
	q := allocsql.New(tx)
	var err error
	if area.AskedCents, err = q.PendingAllocationInflow(ctx, n.ID); err != nil {
		return err
	}
	if n.Kind == "fund" || n.ParentID == nil || nodes[*n.ParentID] == nil {
		return nil
	}
	mgr, err := s.approverOf(ctx, tx, []*Node{nodes[*n.ParentID]})
	if err != nil || mgr == "" || mgr == a.MemberID {
		return err
	}
	area.AskWho, err = q.MemberName(ctx, mgr)
	return err
}

// periodNodes legge i nodi di un periodo con i loro numeri, per id.
func (s *Service) periodNodes(ctx context.Context, tx pgx.Tx, periodID string) (map[string]*Node, error) {
	p, err := s.period(ctx, tx, periodID)
	if err != nil {
		return nil, err
	}
	nodes, err := s.loadNodes(ctx, tx, periodID)
	if err != nil {
		return nil, err
	}
	if _, err := s.computeNumbers(ctx, tx, p, nodes); err != nil {
		return nil, err
	}
	out := make(map[string]*Node, len(nodes))
	for _, n := range nodes {
		out[n.ID] = n
	}
	return out, nil
}

// overspent: quanto gli altri lavori hanno speso o ordinato oltre i loro budget, togliendolo all'area.
func (n *Node) overspent(mine ...string) (sum int64) {
	for id, w := range n.works {
		if !slices.Contains(mine, id) {
			sum += w.used() - w.budget
		}
	}
	return sum
}

// SaveRequestSheet salva il budget di una richiesta e, se chiesto, lo manda in approvazione o chiede per l'area ciò che manca.
func (s *Service) SaveRequestSheet(ctx context.Context, tx pgx.Tx, a engine.Actor, ref string, in SheetInput) (*RequestSheet, error) {
	el, err := s.eng.Get(ctx, tx, a, ref)
	if err != nil {
		return nil, err
	}
	if err := s.requireBudgetWrite(ctx, tx, a, el); err != nil {
		return nil, err
	}
	if !slices.Contains([]string{"", sheetSave, sheetSend, sheetAsk}, in.Action) {
		return nil, engine.InvalidValue("action", "azione non ammessa (save, send, ask)")
	}
	var out *RequestSheet
	// Chi scrive la richiesta di solito non vede i budget delle aree: qui si controlla che scelga tra quelle che gli spettano.
	err = WithFinance(ctx, tx, func() (err error) {
		if out, err = s.requestSheet(ctx, tx, a, el, in.FiscalYearID, true); err != nil {
			return err
		}
		b, err := s.writeSheet(ctx, tx, a, el, out, in)
		if err != nil {
			return err
		}
		switch in.Action {
		case sheetSend:
			_, err = s.Submit(ctx, tx, a, b.ID)
		case sheetAsk:
			err = s.askMissing(ctx, tx, a, el, out.FiscalYearID, in.Reason)
		}
		if err != nil {
			return err
		}
		out, err = s.requestSheet(ctx, tx, a, el, out.FiscalYearID, true)
		return err
	})
	return out, err
}

// writeSheet scrive la bozza: quella che c'è, oppure una nuova (la revisione, se un budget è già approvato).
func (s *Service) writeSheet(ctx context.Context, tx pgx.Tx, a engine.Actor, el *engine.Element, sheet *RequestSheet, in SheetInput) (*Budget, error) {
	if sheet.FiscalYearID == "" {
		return nil, engine.NotFound("fiscal_year_id", "fiscal_year", "esercizio inesistente")
	}
	if id := sqlval.Deref(in.AllocationID); id != "" && !slices.ContainsFunc(sheet.Areas, func(x SheetArea) bool { return x.ID == id }) {
		return nil, engine.InvalidCode("validation.finance.allocation_wrong_node", "allocation_id", "scegli una delle aree da cui possono venire i soldi")
	}
	b := sheet.Budget
	lines := sheetLines(b, in.Lines)
	if b == nil || b.Status == "approved" {
		kind := "requested"
		if b != nil {
			kind = "revised"
		}
		return s.CreateBudget(ctx, tx, a, BudgetInput{Element: el.ID, FiscalYearID: sheet.FiscalYearID, Kind: kind, Lines: lines, AllocationID: in.AllocationID})
	}
	if b.Status != "draft" {
		return nil, engine.InvalidCode("validation.finance.budget_only_draft_editable", "status", "il budget aspetta una decisione: per cambiarlo prima ritiralo")
	}
	if in.AllocationID != nil && *in.AllocationID != sqlval.Deref(b.AllocationID) {
		if err := s.SetBudgetAllocation(ctx, tx, a, b.ID, in.AllocationID); err != nil {
			return nil, err
		}
	}
	return s.SaveLines(ctx, tx, a, b.ID, nil, lines)
}

// sheetLines prepara le righe da salvare: una voce che c'era già tiene mese, centro di costo e fonte di finanziamento.
func sheetLines(b *Budget, in []SheetLine) []LineInput {
	known := map[string]Line{}
	if b != nil {
		for _, l := range b.Lines {
			known[l.ID] = l
		}
	}
	out := make([]LineInput, len(in))
	for i, l := range in {
		note := strings.TrimSpace(l.Note)
		old := known[l.ID]
		out[i] = LineInput{CategoryID: l.CategoryID, AmountCents: l.AmountCents, Note: &note, OrgUnitID: old.OrgUnitID, FundingSourceID: old.FundingSourceID, Period: old.Period, Later: l.Later}
	}
	return out
}

// DeleteRequestSheet elimina la bozza del budget di una richiesta in un esercizio.
func (s *Service) DeleteRequestSheet(ctx context.Context, tx pgx.Tx, a engine.Actor, ref, fyID string) error {
	sheet, err := s.RequestSheetOf(ctx, tx, a, ref, fyID)
	if err != nil {
		return err
	}
	if sheet.Budget == nil || sheet.Budget.Status != "draft" {
		return engine.ErrNotFound
	}
	return s.DeleteDraft(ctx, tx, a, sheet.Budget.ID)
}

// askMissing chiede per l'area ciò che manca al budget appena salvato, tolto quanto è già stato chiesto.
func (s *Service) askMissing(ctx context.Context, tx pgx.Tx, a engine.Actor, el *engine.Element, fyID, reason string) error {
	sheet, err := s.requestSheet(ctx, tx, a, el, fyID, true)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(sheet.Areas, func(x SheetArea) bool { return x.ID == sheet.AreaID })
	if i < 0 || sheet.Budget == nil || sheet.Areas[i].Kind == "fund" { // i soldi di un fondo si vincono, non si chiedono
		return engine.InvalidCode("validation.finance.ask_no_area", "allocation_id", "scegli prima l'area da cui vengono i soldi")
	}
	missing := sheet.Areas[i].missing(sheet.Budget.Lines) - sheet.Areas[i].AskedCents
	if missing <= 0 {
		return engine.InvalidCode("validation.finance.ask_not_needed", "amount_cents", "i soldi ci sono, o sono già stati chiesti")
	}
	switch {
	case el.Confidential:
		reason = engine.ConfLabel(ctx) // chi decide può non vedere la richiesta: il suo titolo non si dice
	case strings.TrimSpace(reason) == "":
		reason = el.Key + " " + el.Title
	}
	_, err = s.askFor(ctx, tx, a, sheet.AreaID, AskInput{AmountCents: missing, Reason: reason}, true)
	return err
}

// missing: quanto manca all'area per pagare queste voci (negativo se avanza); contano le voci dei mesi del suo periodo.
func (r *SheetArea) missing(lines []Line) int64 {
	var mine int64
	from, to := r.StartDate[:len("2006-01")], r.EndDate[:len("2006-01")]
	for _, l := range lines {
		if p := sqlval.Deref(l.Period); p == "" || (p[:len(from)] >= from && p[:len(to)] <= to) {
			mine += l.AmountCents
		}
	}
	return mine - (r.AllocatedCents - r.DividedCents - r.TakenCents - r.PromisedCents)
}
