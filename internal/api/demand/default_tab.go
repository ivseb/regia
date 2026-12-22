package demand

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	pgx "github.com/jackc/pgx/v5"

	financehttp "regia/internal/api/finance"
	portfoliohttp "regia/internal/api/portfolio"
	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/architecture"
	"regia/internal/modules/demand"
	"regia/internal/modules/devsecops"
	"regia/internal/modules/portfolio"
	"regia/internal/modules/risk"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
	"regia/internal/platform/rbac"
)

func (s *Server) tabRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/elements/{ref}/summary", shared.InTenant(s.requestSummary))
	s.budgetTabRoutes(mux)
	mux.HandleFunc("GET /api/v1/architecture/applications/{ref}/360", shared.InTenant(s.application360))
}

// soft dice se un errore va tollerato (il blocco manca) o propagato.
func soft(err error) (bool, error) {
	if err == nil {
		return true, nil
	}
	if errors.Is(err, engine.ErrForbidden) || errors.Is(err, engine.ErrNotFound) {
		return false, nil
	}
	return false, err
}

// SummaryAction è una cosa che manca o che richiede un'azione, con chi deve agire e la scheda dove farla.
type SummaryAction struct {
	Kind  string `json:"kind"`
	Count int    `json:"count,omitempty"`
	// Detail: un nome o un testo che sono dati (un requisito, un controllo, un motivo del motore).
	Detail string `json:"detail,omitempty"`
	// Who: chi deve agire (nomi, ruoli o gruppi, come li mostra l'approvazione).
	Who string `json:"who,omitempty"`
	// Tab: la scheda della richiesta in cui si risolve ("" = nessuna).
	Tab string `json:"tab,omitempty"`
	// Mine: l'azione tocca a chi guarda.
	Mine bool `json:"mine,omitempty"`
	// Step: il passaggio che il blocco ferma («Chiedi l'approvazione»); Remedy: dove si rimedia.
	Step   string         `json:"step,omitempty"`
	Remedy *engine.Remedy `json:"remedy,omitempty"`
}

type sumDecision struct {
	RequestID string   `json:"request_id"`
	Stage     string   `json:"stage"`
	Amount    *int64   `json:"amount_cents"`
	Waiting   []string `json:"waiting"` // chi deve ancora decidere
	StepsDone int      `json:"steps_done"`
	StepsAll  int      `json:"steps_all"`
	CanDecide bool     `json:"can_decide"`
	Inline    bool     `json:"inline"`
	// Stima, importo già approvato e budget affiancati (summary_budget.go).
	EstimateCents *int64 `json:"estimate_cents"`
	ApprovedCents *int64 `json:"approved_cents"`
	BudgetCents   *int64 `json:"budget_cents"`
	BudgetState   string `json:"budget_state"`
}

type sumScore struct {
	Value     *float64 `json:"value"`
	Version   *int     `json:"version"`
	Stale     bool     `json:"stale"`
	Scorecard string   `json:"scorecard,omitempty"`
}

type sumRank struct {
	InRanking     bool     `json:"in_ranking"`
	Position      int      `json:"position"`
	Total         int      `json:"total"`
	Cut           *int     `json:"cut"`
	Funded        *bool    `json:"funded"`
	Pinned        bool     `json:"pinned"`
	EstimateCents *int64   `json:"estimate_cents"`
	Cumulative    int64    `json:"cumulative_cents"`
	BudgetCents   *int64   `json:"budget_cents"`
	ValuePerCost  *float64 `json:"value_per_cost"`
	Mandatory     bool     `json:"mandatory"`
	// Area: la graduatoria ristretta all'area richiedente (e al periodo), quando c'è.
	Area *sumRankArea `json:"area"`
}

type sumRankArea struct {
	UnitID        string `json:"unit_id"`
	Unit          string `json:"unit"`
	PeriodID      string `json:"period_id,omitempty"`
	Period        string `json:"period,omitempty"`
	Position      int    `json:"position"`
	Total         int    `json:"total"`
	Cut           *int   `json:"cut"`
	Funded        *bool  `json:"funded"`
	HasAllocation bool   `json:"has_allocation"`
	Allocated     int64  `json:"allocated_cents"`
	Residual      int64  `json:"residual_cents"`
	// FitsResidual: la stima della richiesta sta nel residuo (nil senza stima o senza stanziamento).
	FitsResidual *bool `json:"fits_residual"`
	// Numeri omogenei per la frase «dentro/sotto»: quanto chiede la richiesta, quanto chiedono quelle che la precedono
	// nell'area (senza gli approvati, già tolti dal residuo) e se il suo budget è già approvato.
	RequestedCents *int64 `json:"requested_cents"`
	BeforeCents    int64  `json:"before_cents"`
	BudgetApproved bool   `json:"budget_approved"`
}

type sumReview struct {
	Key       string `json:"key"`
	Title     string `json:"title"`
	Type      string `json:"type"`
	Team      string `json:"team"`
	Stage     string `json:"stage"`
	Mandatory bool   `json:"mandatory"`
	Missing   int    `json:"required_missing"`
	LateDays  int    `json:"late_days"`
	Impact    string `json:"impact,omitempty"`
}

type sumReviews struct {
	Total     int         `json:"total"`
	Open      int         `json:"open"`
	Mandatory int         `json:"mandatory_open"`
	Items     []sumReview `json:"items"`
}

type sumRequirements struct {
	Total    int      `json:"total"`
	Accept   int      `json:"to_accept"`
	Open     int      `json:"open"`
	ToVerify int      `json:"to_verify"`
	Verified int      `json:"verified"`
	Waived   int      `json:"waived"`
	Expired  int      `json:"expired_exceptions"`
	Ready    bool     `json:"ready"`
	Top      []sumReq `json:"top"`
}

type sumReq struct {
	Key         string `json:"key"`
	Title       string `json:"title"`
	Status      string `json:"status"`
	Application string `json:"application,omitempty"`
}

type sumRisk struct {
	Key   string `json:"key"`
	Title string `json:"title"`
	Phase string `json:"phase"`
	Band  string `json:"band,omitempty"`
	Tone  string `json:"tone,omitempty"`
	Over  bool   `json:"over_appetite"`
	Via   string `json:"via,omitempty"` // la chiave dell'applicazione o della richiesta a cui è legato
	// NoAccess: si vede in breve, ma chi guarda non può aprirlo (lettura per modulo).
	NoAccess bool `json:"no_access,omitempty"`
}

// briefOnly dice se l'elemento di un tipo con lettura propria si vede solo in breve: l'attore non legge il tipo
// e non è coinvolto in quell'elemento.
func (s *Server) briefOnly(ctx context.Context, tx pgx.Tx, actor engine.Actor, typeKey, id string) (bool, error) {
	if engine.CanReadType(actor, typeKey) {
		return false, nil
	}
	ok, err := s.Engine.CanRead(ctx, tx, actor, id)
	return !ok, err
}

type requestSummaryOut struct {
	Key          string           `json:"key"`
	Decision     *sumDecision     `json:"decision"`
	Score        *sumScore        `json:"score"`
	Rank         *sumRank         `json:"rank"`
	Reviews      *sumReviews      `json:"reviews"`
	Requirements *sumRequirements `json:"requirements"`
	Risks        []sumRisk        `json:"risks"`
	Impacts      int              `json:"impacts"`
	DaysInStage  *int             `json:"days_in_stage"`
	Missing      []SummaryAction  `json:"missing"`
	// Budget e controllo del budget nel processo (summary_budget.go).
	Budget      *sumBudget          `json:"budget"`
	BudgetCheck *engine.BudgetCheck `json:"budget_check"`
}

func (s *Server) requestSummary(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	financehttp.BudgetJSON(&financehttp.Server{State: s.State}, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*requestSummaryOut, error) {
		return s.buildRequestSummary(r, p, tx)
	})
}

// summaryDaysInStage conta i giorni dall'ultimo passaggio di fase (o dalla creazione, se non ce ne sono stati).
func summaryDaysInStage(ctx context.Context, tx pgx.Tx, el *engine.Element, out *requestSummaryOut) {
	since := el.CreatedAt
	if last, err := engine.LastStateChange(ctx, tx, el.ID); err == nil && last != nil {
		since = *last
	}
	days := int(time.Since(since).Hours() / 24)
	out.DaysInStage = &days
}

// summaryDecision mette nella sintesi la prima approvazione in attesa: passi fatti, chi si aspetta e se chi guarda può decidere subito.
func summaryDecision(apr []approval.RequestView, out *requestSummaryOut) {
	for _, ar := range apr {
		if ar.Status != "pending" {
			continue
		}
		d := &sumDecision{RequestID: ar.ID, Stage: ar.Stage, Amount: ar.AmountCents, Waiting: []string{}, StepsAll: len(ar.Steps), Inline: true}
		for _, st := range ar.Steps {
			if st.Decision != "pending" && st.Decision != "" {
				d.StepsDone++
				continue
			}
			d.Waiting = append(d.Waiting, st.Approver)
			if st.Yours() {
				d.CanDecide = true
				d.Inline = d.Inline && st.InlineDecision
			}
		}
		out.Decision = d
		who := strings.Join(d.Waiting, ", ")
		out.Missing = append(out.Missing, SummaryAction{Kind: "decision", Detail: ar.Stage, Who: who, Tab: "approvals", Mine: d.CanDecide})
		break
	}
}

// summaryRank aggiunge posizione, linea di taglio, budget e stanziamento dell'area: le stesse funzioni della pagina Graduatoria.
func (s *Server) summaryRank(r *http.Request, p *auth.Principal, tx pgx.Tx, el *engine.Element, dv *demand.View, out *requestSummaryOut) error {
	rk, err := (&portfoliohttp.Server{State: s.State}).RankingScoped(r, p, tx, nil)
	if ok, err2 := soft(err); err2 != nil {
		return err2
	} else if ok {
		out.Rank = &sumRank{Total: len(rk.Items), Cut: rk.Cut, BudgetCents: rk.BudgetCents}
		for _, it := range rk.Items {
			if it.ID != el.ID {
				continue
			}
			out.Rank.InRanking, out.Rank.Position, out.Rank.Funded, out.Rank.Pinned = true, it.Position, it.Funded, it.Pinned
			out.Rank.EstimateCents, out.Rank.Cumulative, out.Rank.ValuePerCost, out.Rank.Mandatory = it.EstimateCents, it.CumulativeCents, it.ValuePerCost, it.IsMandatory
			out.Score = &sumScore{Value: it.Score, Version: it.ScoreVersion, Stale: it.ScoreStale}
		}
		if rk.Scorecard != nil && out.Score != nil {
			out.Score.Scorecard = rk.Scorecard.Name
		}
		if out.Rank.InRanking && dv.RequestingUnitID != nil {
			area, err := s.requestArea(r, p, tx, el.ID, *dv.RequestingUnitID, dv.BudgetPeriodID, out.Rank.EstimateCents)
			if err != nil {
				return err
			}
			out.Rank.Area = area
		}
	}
	return nil
}

// summaryReviews aggiunge le valutazioni (questionari) aperte della richiesta, con le prime cinque, e la voce che manca se ce ne sono di aperte.
func (s *Server) summaryReviews(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, closed bool, out *requestSummaryOut) error {
	er, err := s.Reviews.ForElement(ctx, tx, actor, el.ID)
	if ok, err2 := soft(err); err2 != nil {
		return err2
	} else if ok {
		rv := &sumReviews{Items: []sumReview{}}
		for _, it := range er.Items {
			if it.Superseded {
				continue
			}
			rv.Total++
			if it.StateCategory == "done" || it.StateCategory == "cancelled" || it.Stage == "concluded" || it.Stage == "cancelled" {
				continue
			}
			rv.Open++
			if it.Mandatory {
				rv.Mandatory++
			}
			if len(rv.Items) < 5 {
				x := sumReview{Key: it.Key, Title: it.Title, Type: it.TypeName, Team: it.Team, Stage: it.Stage, Mandatory: it.Mandatory, Missing: it.RequiredMissing, LateDays: it.LateDays}
				if it.Application != nil {
					x.Impact = *it.Application
				}
				rv.Items = append(rv.Items, x)
			}
		}
		out.Reviews = rv
		if rv.Open > 0 && !closed {
			teams := []string{}
			for _, it := range rv.Items {
				if it.Team != "" && !slices.Contains(teams, it.Team) {
					teams = append(teams, it.Team)
				}
			}
			out.Missing = append(out.Missing, SummaryAction{Kind: "reviews", Count: rv.Open, Who: strings.Join(teams, ", "), Tab: "assessments"})
		}
	}
	return nil
}

// summaryRequirements aggiunge la copertura dei requisiti, la stessa che pilota i gate; con il progetto che porta avanti la richiesta i requisiti stanno nel progetto.
func (s *Server) summaryRequirements(ctx context.Context, tx pgx.Tx, el *engine.Element, led bool, out *requestSummaryOut) error {
	if led {
		// i requisiti stanno nella scheda «Requisiti» del progetto
	} else if sum, _, err := s.Requirements.Coverage(ctx, tx, el); err == nil {
		rq := &sumRequirements{Total: sum.Total, Open: sum.Open, ToVerify: sum.ToVerify, Verified: sum.Verified, Waived: sum.Waived,
			Expired: sum.ExpiredExceptions, Ready: sum.Ready, Top: []sumReq{}}
		for _, m := range sum.Missing {
			if m.Status == "proposed" {
				rq.Accept++
			}
			if len(rq.Top) < 5 {
				rq.Top = append(rq.Top, sumReq{Key: m.Key, Title: m.Title, Status: m.Status, Application: m.Application})
			}
		}
		// «Aperti» comprende quelli da accettare: si mostrano separati.
		rq.Open -= rq.Accept
		out.Requirements = rq
		if rq.Accept > 0 {
			out.Missing = append(out.Missing, SummaryAction{Kind: "req_accept", Count: rq.Accept, Tab: "requirements"})
		}
		if rq.Open > 0 {
			out.Missing = append(out.Missing, SummaryAction{Kind: "req_open", Count: rq.Open, Tab: "requirements"})
		}
		if rq.ToVerify > 0 {
			out.Missing = append(out.Missing, SummaryAction{Kind: "req_verify", Count: rq.ToVerify, Tab: "requirements"})
		}
	} else if _, e := soft(err); e != nil {
		return e
	}
	return nil
}

// summaryRisks aggiunge gli impatti e i rischi della richiesta e delle applicazioni toccate dai suoi impatti.
func (s *Server) summaryRisks(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, off map[string]bool, out *requestSummaryOut) error {
	apps, err := s.requestApps(ctx, tx, el.ID)
	if err != nil {
		return err
	}
	out.Impacts = len(apps)
	if !off["grc"] {
		if out.Risks, err = s.risksLinked(ctx, tx, actor, append([]string{el.ID}, appIDs(apps)...), apps); err != nil {
			return err
		}
		for _, rk := range out.Risks {
			if rk.Over {
				out.Missing = append(out.Missing, SummaryAction{Kind: "risk_over", Detail: rk.Key + " " + rk.Title, Tab: ""})
				break
			}
		}
	}
	return nil
}

// summaryBlocked aggiunge i blocchi del motore sul passaggio in avanti che la sintesi non copre già; se il passaggio aspetta solo il progetto non è una cosa che manca qui.
func (s *Server) summaryBlocked(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, out *requestSummaryOut) error {
	if tr, err := s.Engine.Available(ctx, tx, actor, el); err == nil {
		for _, t := range tr {
			if !t.Forward {
				continue
			}
			// Il passaggio aspetta solo il progetto nato dalla richiesta: non è una cosa che manca qui, e «Cosa
			// faccio adesso» lo dice già («aspetta il progetto», request_path.go). Con altri blocchi restano tutti.
			if waits, err := s.onlyWaitsProject(ctx, tx, el, t); err != nil {
				return err
			} else if waits {
				break
			}
			out.Missing = append(out.Missing, blockedActions(t)...)
			break
		}
	}
	return nil
}

// blockedActions trasforma ogni cancello non superato del passaggio in una voce «bloccato», con la scheda che lo risolve.
func blockedActions(t engine.TransitionView) []SummaryAction {
	var missing []SummaryAction
	for _, g := range t.Gates {
		if g.Passed {
			continue
		}
		a := SummaryAction{Kind: "blocked", Detail: g.Message, Step: t.Label, Remedy: g.Remedy}
		// Un motivo che nomina già la fase d'arrivo («per passare a «Triage» compila…») si legge da
		// solo: il nome del pulsante davanti lo ripeterebbe («Per «Prendi in carico»: per passare a…»).
		if namesPhase(g.Message, t.To) {
			a.Step = ""
		}
		switch {
		case g.Remedy != nil && g.Remedy.Kind == "tab":
			a.Tab = g.Remedy.Target
		case g.Remedy != nil && (g.Remedy.Kind == "field" || g.Remedy.Kind == "estimate"):
			a.Tab = "details"
		case g.Remedy == nil && (g.Key == "required_fields" || g.Key == "outcome_fields"):
			a.Tab = "details"
		}
		missing = append(missing, a)
	}
	return missing
}

// summaryMissingScoreAndEstimate segna come mancanti il punteggio e la stima di una richiesta aperta; con il progetto che porta avanti la richiesta il punteggio è facoltativo.
func summaryMissingScoreAndEstimate(out *requestSummaryOut, dv *demand.View, closed, led bool) {
	if out.Score == nil || out.Score.Value == nil {
		if !closed && !led {
			out.Missing = append(out.Missing, SummaryAction{Kind: "score", Tab: "details"})
		}
	}
	if !closed && dv.EstimateLowCents == nil && dv.EstimateHighCents == nil {
		out.Missing = append(out.Missing, SummaryAction{Kind: "estimate", Tab: "details"})
	}
}

func (s *Server) buildRequestSummary(r *http.Request, p *auth.Principal, tx pgx.Tx) (*requestSummaryOut, error) {
	ctx := r.Context()
	actor := shared.ActorOf(r, p)
	el, err := s.Engine.Get(ctx, tx, actor, r.PathValue("ref"))
	if err != nil {
		return nil, err
	}
	if el.TypeKey != demand.TypeKey {
		return nil, engine.InvalidCode("validation.default_tab.summary_of_request", "ref", "la sintesi è di una richiesta")
	}
	off, err := s.ModulesOff(ctx, p.TenantID)
	if err != nil {
		return nil, err
	}
	out := &requestSummaryOut{Key: el.Key, Risks: []sumRisk{}, Missing: []SummaryAction{}}
	closed := el.StateCategory == "done" || el.StateCategory == "cancelled"

	summaryDaysInStage(ctx, tx, el, out)

	// Decisione in attesa.
	apr, err := s.Approvals.ForElement(ctx, tx, actor, el.ID)
	if err != nil {
		return nil, err
	}
	summaryDecision(apr, out)

	dv, err := s.Demand.View(ctx, tx, el.ID)
	if err != nil {
		return nil, err
	}
	if dv != nil {
		if err := s.summaryBudget(ctx, tx, actor, el, out, apr, dv.EstimateHighCents, closed); err != nil {
			return nil, err
		}
	}

	if !closed {
		if err := s.summaryRank(r, p, tx, el, dv, out); err != nil {
			return nil, err
		}
	}
	if out.Score == nil && dv.Score != nil {
		out.Score = &sumScore{Value: dv.Score}
	}
	// Quando è il progetto a portare avanti la richiesta (projectLed) il punteggio di portafoglio è facoltativo: non
	// è una cosa che manca, a meno che un controllo del processo lo chieda (e allora lo dice il passaggio bloccato).
	// I requisiti si accettano e si verificano sul progetto.
	led := s.ProjectLed(ctx, tx, el)
	summaryMissingScoreAndEstimate(out, dv, closed, led)

	if !off["demand"] {
		if err := s.summaryReviews(ctx, tx, actor, el, closed, out); err != nil {
			return nil, err
		}
	}

	if err := s.summaryRequirements(ctx, tx, el, led, out); err != nil {
		return nil, err
	}

	if err := s.summaryRisks(ctx, tx, actor, el, off, out); err != nil {
		return nil, err
	}

	if err := s.summaryBlocked(ctx, tx, actor, el, out); err != nil {
		return nil, err
	}
	return out, nil
}

// onlyWaitsProject: i controlli non superati del passaggio dipendono tutti dal progetto della richiesta (rimedio
// «project»: che sia partito, o che sia chiuso) e quel progetto c'è ed è aperto.
func (s *Server) onlyWaitsProject(ctx context.Context, tx pgx.Tx, el *engine.Element, t engine.TransitionView) (bool, error) {
	failing := 0
	for _, g := range t.Gates {
		if g.Passed {
			continue
		}
		if g.Remedy == nil || g.Remedy.Kind != "project" {
			return false, nil
		}
		failing++
	}
	if failing == 0 {
		return false, nil
	}
	p, err := s.openProjectOf(ctx, tx, el.ID)
	return p != nil, err
}

// namesPhase: il motivo di un blocco cita la fase d'arrivo tra le virgolette basse («Triage»).
func namesPhase(message, phase string) bool {
	return phase != "" && strings.Contains(strings.ToLower(message), "«"+strings.ToLower(phase)+"»")
}

type reqApp = architecture.AppRef

func appIDs(a []reqApp) []string {
	ids := make([]string, len(a))
	for i, x := range a {
		ids[i] = x.ID
	}
	return ids
}

// requestApps: le applicazioni degli impatti della richiesta (quelle che l'attore può leggere).
func (s *Server) requestApps(ctx context.Context, tx pgx.Tx, requestID string) ([]reqApp, error) {
	return architecture.ApplicationsImpactedBy(ctx, tx, requestID)
}

// risksLinked: i rischi legati agli elementi indicati (con fascia del residuo), da una lettura sola del registro.
func (s *Server) risksLinked(ctx context.Context, tx pgx.Tx, actor engine.Actor, ids []string, apps []reqApp) ([]sumRisk, error) {
	out := []sumRisk{}
	via := map[string]string{} // chiave del rischio -> elemento a cui è legato
	for _, id := range ids {
		el, err := s.Engine.Get(ctx, tx, actor, id)
		if err != nil {
			if ok, e := soft(err); e != nil {
				return nil, e
			} else if !ok {
				continue
			}
		}
		links, err := s.Engine.ElementLinks(ctx, tx, actor, el)
		if err != nil {
			return nil, err
		}
		for _, l := range links.Relations {
			if l.Type == risk.RiskType {
				if _, dup := via[l.Key]; !dup {
					via[l.Key] = el.Key
				}
			}
		}
	}
	if len(via) == 0 || s.Risk == nil {
		return out, nil
	}
	reg, err := s.Risk.Risks(ctx, tx, actor, risk.RiskFilter{Linked: true})
	if ok, e := soft(err); e != nil {
		return nil, e
	} else if !ok {
		return out, nil
	}
	for _, it := range reg.Items {
		v, ok := via[it.Key]
		if !ok || it.PhaseCategory == "done" || it.PhaseCategory == "cancelled" {
			continue
		}
		x := sumRisk{Key: it.Key, Title: it.Title, Phase: it.Phase, Via: v}
		if x.NoAccess, err = s.briefOnly(ctx, tx, actor, risk.RiskType, it.ID); err != nil {
			return nil, err
		}
		sc := it.Residual
		if sc == nil {
			sc = it.Inherent
		}
		if sc != nil {
			x.Band, x.Tone, x.Over = sc.BandName, sc.Tone, sc.Over
		}
		out = append(out, x)
	}
	return out, nil
}

// areaPeriod dà il periodo della graduatoria di area: quello della richiesta oppure quello in corso (il primo aperto o l'ultimo se nessuno è in corso).
func (s *Server) areaPeriod(ctx context.Context, tx pgx.Tx, periodID *string) string {
	period := ""
	if periodID != nil {
		period = *periodID
	} else if per, err := s.Finance.Periods(ctx, tx, ""); err == nil {
		today := time.Now().Format(time.DateOnly)
		var open, last string
		for _, pr := range per {
			if pr.Status != "closed" && pr.Start <= today && pr.End >= today {
				period = pr.ID
				break
			}
			if open == "" && (pr.Status == "open" || pr.Status == "closing") {
				open = pr.ID
			}
			last = pr.ID
		}
		if period == "" {
			period = open
		}
		if period == "" {
			period = last
		}
	}
	return period
}

// requestArea restringe la graduatoria all'area richiedente e al periodo (quello della richiesta oppure quello
// in corso) e legge lo stanziamento: è la stessa funzione della pagina Graduatoria con area e periodo scelti.
func (s *Server) requestArea(r *http.Request, p *auth.Principal, tx pgx.Tx, requestID, unitID string, periodID *string, estimate *int64) (*sumRankArea, error) {
	ctx := r.Context()
	period := s.areaPeriod(ctx, tx, periodID)
	r2 := r.Clone(ctx)
	r2.URL = &url.URL{Path: r.URL.Path, RawQuery: url.Values{"unit": {unitID}, "period": {period}}.Encode()}
	rk, err := (&portfoliohttp.Server{State: s.State}).RankingScoped(r2, p, tx, nil)
	if ok, e := soft(err); e != nil {
		return nil, e
	} else if !ok || rk.Scope == nil {
		return nil, nil
	}
	// Il budget dell'area è il residuo del nodo, da cui i budget approvati sono già stati tolti: la graduatoria si
	// ricalcola senza ricontarli (altrimenti «sotto la linea» confronta il cumulato intero con il residuo).
	if rk.Scope.HasAllocation && rk.BudgetCents != nil {
		res := rk.Scope.ResidualCents
		rk2, err := s.Portfolio.RankingFor(ctx, tx, shared.ActorOf(r2, p), &res, portfolio.RankFilter{UnitID: unitID, PeriodID: period, ResidualAllocationID: rk.Scope.AllocationID})
		if err != nil {
			return nil, err
		}
		rk2.Scope, rk2.BudgetSource = rk.Scope, rk.BudgetSource
		rk = rk2
	}
	a := &sumRankArea{UnitID: unitID, Unit: rk.Scope.Unit, PeriodID: rk.Scope.PeriodID, Period: rk.Scope.Period, Total: len(rk.Items), Cut: rk.Cut,
		HasAllocation: rk.Scope.HasAllocation, Allocated: rk.Scope.AllocatedCents, Residual: rk.Scope.ResidualCents}
	for _, it := range rk.Items {
		if it.ID == requestID {
			a.Position, a.Funded, a.BudgetApproved = it.Position, it.Funded, it.BudgetApproved
			a.RequestedCents = it.EstimateCents
			if !it.BudgetApproved && it.EstimateCents != nil {
				a.BeforeCents = max(it.CumulativeCents-*it.EstimateCents, 0)
			}
		}
	}
	if a.Position == 0 {
		return nil, nil
	}
	if a.HasAllocation && estimate != nil {
		f := *estimate <= a.Residual
		a.FitsResidual = &f
	}
	return a, nil
}

type a360Owner struct {
	Role string `json:"role"`
	Name string `json:"name"`
}

type a360Node struct {
	Key         string  `json:"key"`
	Code        *string `json:"code"`
	Name        string  `json:"name"`
	Criticality *string `json:"criticality"`
	Via         string  `json:"via"`
}

type a360Deps struct {
	Dependencies []a360Node `json:"dependencies"`
	Dependents   []a360Node `json:"dependents"`
}

type a360Impact = architecture.AppImpact

type a360Vuln struct {
	ID       string     `json:"id"`
	CVE      string     `json:"cve"`
	Severity string     `json:"severity"`
	Package  *string    `json:"package"`
	DueAt    *time.Time `json:"due_at"`
	DaysLeft *int       `json:"days_left"`
	Overdue  bool       `json:"overdue"`
}

type a360Vulns struct {
	Open         int        `json:"open"`
	Overdue      int        `json:"overdue"`
	Soon         int        `json:"soon"`
	CriticalOpen int        `json:"critical_open"`
	CriticalProd int        `json:"critical_prod"`
	KEVOpen      int        `json:"kev_open"` // da correggere e usate in attacchi nel mondo
	Exceptions   int        `json:"exceptions"`
	Items        []a360Vuln `json:"items"`
}

type a360Release struct {
	Service     string    `json:"service"`
	Environment string    `json:"environment"`
	Production  bool      `json:"production"`
	Version     string    `json:"version"`
	At          time.Time `json:"at"`
	Status      string    `json:"checks_status"`
	Request     *string   `json:"request_key"`
}

type a360Releases struct {
	Services   int           `json:"services"`
	OnPipeline int           `json:"on_pipeline"`
	Stale      int           `json:"stale"`
	Unscanned  int           `json:"unscanned"`
	Latest     []a360Release `json:"latest"`
}

type a360GateCell struct {
	Environment string `json:"environment"`
	Production  bool   `json:"production"`
	Result      string `json:"result"` // pass | warn | fail | "" (nessuna decisione)
	Mode        string `json:"mode"`
	Version     string `json:"version,omitempty"`
	Reasons     int    `json:"failing_reasons"`
}

type a360Gate struct {
	Configured bool           `json:"configured"`
	Cells      []a360GateCell `json:"cells"`
	Failing    int            `json:"failing"`
	Overrides  int            `json:"overrides_pending"`
}

type a360Pipeline struct {
	Configured bool     `json:"configured"`
	Status     string   `json:"status"`
	Class      string   `json:"class"`
	Missing    []string `json:"missing"`
	Services   int      `json:"services"`
}

type a360Control struct {
	Key           string `json:"key"`
	Title         string `json:"title"`
	Effectiveness string `json:"effectiveness"`
	Valid         bool   `json:"valid"`
}

type a360Framework struct {
	Key     string `json:"key"`
	Name    string `json:"name"`
	Worst   string `json:"worst"`
	Percent int    `json:"percent"`
	Gaps    int    `json:"gaps"`
}

type a360Compliance struct {
	Applicable int             `json:"applicable"`
	Covered    int             `json:"covered"`
	Percent    int             `json:"percent"`
	Gaps       int             `json:"gaps"` // requisiti senza controllo o senza evidenza valida
	Frameworks []a360Framework `json:"frameworks"`
	Controls   []a360Control   `json:"controls"`
	Invalid    int             `json:"controls_invalid"`
}

type a360Incident = risk.ApplicationIncident

type a360Doc struct {
	Key        string `json:"key"`
	Title      string `json:"title"`
	Space      string `json:"space"`
	Controlled bool   `json:"controlled"`
}

type a360Out struct {
	Key             string          `json:"key"`
	ID              string          `json:"id"`
	Owners          []a360Owner     `json:"owners"`
	Team            *string         `json:"team"`
	TeamLead        *string         `json:"team_lead"`
	Actions         []SummaryAction `json:"actions"`
	Deps            *a360Deps       `json:"deps"`
	Requests        []a360Impact    `json:"requests"`
	RequestsOpen    int             `json:"requests_open"`
	Vulns           *a360Vulns      `json:"vulns"`
	Releases        *a360Releases   `json:"releases"`
	Gate            *a360Gate       `json:"gate"`
	Pipeline        *a360Pipeline   `json:"pipeline"`
	Compliance      *a360Compliance `json:"compliance"`
	Risks           []sumRisk       `json:"risks"`
	RisksOpen       int             `json:"risks_open"`
	Incidents       []a360Incident  `json:"incidents"`
	IncidentsOpen   int             `json:"incidents_open"`
	Documents       []a360Doc       `json:"documents"`
	HasRisks        bool            `json:"has_risks"`
	HasIncidents    bool            `json:"has_incidents"`
	HasDocuments    bool            `json:"has_documents"`
	HasCompliance   bool            `json:"has_compliance"`
	HasDevsecops    bool            `json:"has_devsecops"`
	HasArchitecture bool            `json:"has_architecture"`
}

func (s *Server) application360(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true, Finance: p.Can(rbac.FinanceRead), Member: p.MemberID}, func(tx pgx.Tx) error {
		out, err := s.buildApplication360(r.Context(), p, shared.ActorOf(r, p), tx, r.PathValue("ref"))
		if err != nil {
			return err
		}
		shared.WriteJSON(w, http.StatusOK, out)
		return nil
	})
	if err != nil {
		s.EngineError(w, r, err)
	}
}

func isOpenCat(c string) bool { return c != "done" && c != "cancelled" }

// app360 raccoglie ciò che serve ai passi che compongono la vista 360 di un'applicazione; con l'applicazione riunita in un'altra
// le voci «da fare» sui suoi servizi non si aggiungono (stanno là).
type app360 struct {
	s      *Server
	ctx    context.Context
	tx     pgx.Tx
	actor  engine.Actor
	el     *engine.Element
	out    *a360Out
	joined bool
}

// add aggiunge una voce «da fare», tranne quelle sui servizi se l'applicazione è riunita in un'altra.
func (b *app360) add(a SummaryAction) {
	if b.joined && slices.Contains([]string{"no_owner", "no_service", "gate_fail", "gate_override", "pipeline_gap"}, a.Kind) {
		return
	}
	b.out.Actions = append(b.out.Actions, a)
}

// owners riempie i responsabili (titolari dei ruoli sull'elemento) e il team con il suo responsabile; senza nessuno dei due segna «no_owner».
func (b *app360) owners() {
	ctx, tx, el, out, s := b.ctx, b.tx, b.el, b.out, b.s
	if sh, err := engine.Stakeholders(ctx, tx, el.ID); err == nil {
		for _, x := range sh {
			out.Owners = append(out.Owners, a360Owner{Role: x.RoleName, Name: x.Name})
		}
	}
	if app, err := s.Architecture.Application(ctx, tx, el.ID); err == nil && app != nil {
		out.Team = app.Team
		if app.TeamID != nil {
			if lead, err := architecture.TeamLeadName(ctx, tx, *app.TeamID); err == nil {
				out.TeamLead = lead
			}
		}
	}
	if out.Team == nil && len(out.Owners) == 0 {
		b.add(SummaryAction{Kind: "no_owner", Tab: "details"})
	}
}

// dependencies riempie la mappa piccola delle dipendenze: un livello in ciascun verso.
func (b *app360) dependencies() error {
	ctx, tx, actor, el, out, s := b.ctx, b.tx, b.actor, b.el, b.out, b.s
	deps := &a360Deps{Dependencies: []a360Node{}, Dependents: []a360Node{}}
	for _, dir := range []string{"dependencies", "dependents"} {
		res, err := s.Architecture.Impact(ctx, tx, actor, el.ID, dir, 1)
		if ok, e := soft(err); e != nil {
			return e
		} else if !ok {
			continue
		}
		for _, it := range res.Items {
			if it.Level != 1 || it.Type != architecture.AppType {
				continue
			}
			n := a360Node{Key: it.Key, Code: it.Code, Name: it.Name, Criticality: it.Criticality, Via: it.Via}
			if dir == "dependencies" {
				deps.Dependencies = append(deps.Dependencies, n)
			} else {
				deps.Dependents = append(deps.Dependents, n)
			}
		}
	}
	out.Deps, out.HasArchitecture = deps, true
	return nil
}

// openImpacts conta le richieste e gli impatti aperti sull'applicazione che chi guarda può leggere e ne tiene i primi cinque.
func (b *app360) openImpacts() error {
	ctx, tx, actor, el, out, s := b.ctx, b.tx, b.actor, b.el, b.out, b.s
	imps, err := architecture.OpenImpactsOfApplication(ctx, tx, el.ID)
	if err != nil {
		return err
	}
	for _, ir := range imps {
		if ok, err := s.Engine.CanRead(ctx, tx, actor, ir.ID); err != nil {
			return err
		} else if !ok {
			continue
		}
		out.RequestsOpen++
		if len(out.Requests) < 5 {
			out.Requests = append(out.Requests, ir.Impact)
		}
	}
	return nil
}

// devsecops riempie, nell'ordine, vulnerabilità, rilasci, cancello e pipeline dell'applicazione.
func (b *app360) devsecops() error {
	b.out.HasDevsecops = true
	for _, step := range []func() error{b.vulns, b.releases, b.gate, b.pipeline} {
		if err := step(); err != nil {
			return err
		}
	}
	return nil
}

// vulns riempie i numeri delle vulnerabilità e, per chi le può leggere, le prime cinque; segnala scadute e, secondo l'origine del software, critiche o sfruttate nel mondo.
func (b *app360) vulns() error {
	ctx, tx, actor, el, out, s := b.ctx, b.tx, b.actor, b.el, b.out, b.s
	kpi, err := s.DevSecOps.ApplicationKPIs(ctx, tx, actor, el.ID)
	if ok, e := soft(err); e != nil {
		return e
	} else if ok {
		v := &a360Vulns{Open: kpi.Open, Overdue: kpi.Overdue, Soon: kpi.Soon, CriticalOpen: kpi.CriticalOpen,
			CriticalProd: kpi.CriticalProd, KEVOpen: kpi.KEVOpen, Exceptions: kpi.Exceptions, Items: []a360Vuln{}}
		// I numeri restano a tutti; l'elenco con CVE e pacchetto è di chi legge le vulnerabilità.
		list := &devsecops.VulnList{}
		if actor.Has(rbac.VulnRead) || actor.Has(rbac.TenantAdmin) {
			if list, err = s.DevSecOps.ListVulns(ctx, tx, actor, devsecops.VulnFilter{Application: el.ID, Stage: "open", Limit: 5}); err != nil {
				return err
			}
		}
		for _, it := range list.Items {
			v.Items = append(v.Items, a360Vuln{ID: it.ID, CVE: it.CVE, Severity: it.Severity, Package: it.Package, DueAt: it.DueAt, DaysLeft: it.DaysLeft, Overdue: it.Overdue})
		}
		out.Vulns = v
		if v.Overdue > 0 {
			b.add(SummaryAction{Kind: "vuln_overdue", Count: v.Overdue, Tab: "production"})
		}
		// Il software di terze parti non si corregge da noi: il numero delle critiche è rumore
		// (la scheda dell'applicazione dice cosa fare); conta solo ciò che è usato in attacchi nel mondo.
		origin, err := architecture.ApplicationOrigin(ctx, tx, el.ID)
		if err != nil {
			return err
		}
		switch {
		case origin == "third_party":
			if v.KEVOpen > 0 {
				b.add(SummaryAction{Kind: "vuln_kev", Count: v.KEVOpen, Tab: "production"})
			}
		case v.CriticalOpen > 0:
			b.add(SummaryAction{Kind: "vuln_critical", Count: v.CriticalOpen, Tab: "production"})
		}
	}
	return nil
}

// releases riempie il numero di servizi e gli ultimi quattro rilasci; senza servizi segna «no_service».
func (b *app360) releases() error {
	ctx, tx, actor, el, out, s := b.ctx, b.tx, b.actor, b.el, b.out, b.s
	panel, err := s.DevSecOps.Panel(ctx, tx, actor, el.ID)
	if ok, e := soft(err); e != nil {
		return e
	} else if ok {
		rl := &a360Releases{Services: panel.KPIs.Services, OnPipeline: panel.KPIs.OnPipeline, Stale: panel.KPIs.Stale.Now, Unscanned: panel.KPIs.Unscanned, Latest: []a360Release{}}
		for _, g := range panel.Changes {
			for _, x := range g.Releases {
				a := a360Release{Service: x.Service, Environment: x.Environment, Production: x.Production, Version: x.Version, At: x.At, Status: x.ChecksStatus}
				if x.Change != nil {
					a.Request = x.Change.RequestKey
				}
				rl.Latest = append(rl.Latest, a)
			}
		}
		slices.SortFunc(rl.Latest, func(a, b a360Release) int { return b.At.Compare(a.At) })
		if len(rl.Latest) > 4 {
			rl.Latest = rl.Latest[:4]
		}
		out.Releases = rl
		if rl.Services == 0 {
			b.add(SummaryAction{Kind: "no_service", Tab: "production"})
		}
	}
	return nil
}

// gate riempie lo stato del cancello per ambiente, con i blocchi e le deroghe in attesa.
func (b *app360) gate() error {
	ctx, tx, actor, el, out, s := b.ctx, b.tx, b.actor, b.el, b.out, b.s
	gp, err := s.DevSecOps.GatePanel(ctx, tx, actor, el.ID)
	if ok, e := soft(err); e != nil {
		return e
	} else if ok {
		g := &a360Gate{Configured: gp.Configured, Cells: []a360GateCell{}}
		for _, c := range gp.Cells {
			cell := a360GateCell{Environment: c.Environment, Production: c.Production}
			if c.Outcome != nil {
				cell.Result, cell.Mode, cell.Version = c.Outcome.Result, c.Outcome.Mode, c.Outcome.Version
				for _, rs := range c.Outcome.Reasons {
					if rs.Status == "fail" {
						cell.Reasons++
					}
				}
			}
			if c.Installed && cell.Result == "fail" {
				// La versione gira già: non è «bloccata adesso», e non c'è niente da sbloccare.
				cell.Result, cell.Reasons = "installed", 0
			}
			if cell.Result == "fail" {
				g.Failing++
			}
			g.Cells = append(g.Cells, cell)
		}
		for _, o := range gp.Overrides {
			if o.Status == "pending" {
				g.Overrides++
			}
		}
		out.Gate = g
		if g.Failing > 0 {
			b.add(SummaryAction{Kind: "gate_fail", Count: g.Failing, Tab: "gate"})
		}
		if g.Overrides > 0 {
			b.add(SummaryAction{Kind: "gate_override", Count: g.Overrides, Tab: "gate"})
		}
	}
	return nil
}

// pipeline riempie lo stato della pipeline dell'applicazione e segna le lacune se la pipeline è configurata.
func (b *app360) pipeline() error {
	ctx, tx, actor, el, out, s := b.ctx, b.tx, b.actor, b.el, b.out, b.s
	pv, err := s.DevSecOps.PipelineOf(ctx, tx, actor, el.ID)
	if ok, e := soft(err); e != nil {
		return e
	} else if ok && len(pv.Applications) > 0 {
		a := pv.Applications[0].Application
		pl := &a360Pipeline{Configured: pv.Configured, Status: a.Status, Class: a.Class, Missing: []string{}, Services: len(a.Services)}
		for _, c := range a.Required {
			if c.Status == "missing" || c.Status == "weaker" {
				pl.Missing = append(pl.Missing, c.Name)
			}
		}
		out.Pipeline = pl
		if pl.Configured && (a.Status == devsecops.StOff || a.Status == devsecops.StPartial) {
			b.add(SummaryAction{Kind: "pipeline_gap", Count: len(pl.Missing), Detail: strings.Join(pl.Missing, ", "), Tab: "production"})
		}
	}
	return nil
}

// compliance riempie i controlli e le normative del perimetro: copertura, lacune e i sei controlli più scoperti.
func (b *app360) compliance() error {
	ctx, tx, actor, el, out, s := b.ctx, b.tx, b.actor, b.el, b.out, b.s
	sc, err := s.GRC.ScopeCompliance(ctx, tx, actor, "application", el.Key)
	if ok, e := soft(err); e != nil {
		return e
	} else if ok {
		c := &a360Compliance{Applicable: sc.Counts.Applicable, Covered: sc.Counts.Covered, Percent: sc.Counts.Percent,
			Gaps: sc.Counts.NoControl + sc.Counts.NoEvidence + sc.Counts.Partial, Frameworks: []a360Framework{}, Controls: []a360Control{}}
		seen := map[string]int{}
		for _, f := range sc.Frameworks {
			c.Frameworks = append(c.Frameworks, a360Framework{Key: f.Key, Name: f.Name, Worst: f.Worst, Percent: f.Percent, Gaps: f.NoControl + f.NoEvidence + f.Partial})
			for _, it := range f.Items {
				for _, ct := range it.Controls {
					valid := false
					for _, ev := range ct.Evidence {
						if ev.Status == "valid" || ev.Status == "expiring" {
							valid = true
						}
					}
					if i, dup := seen[ct.Key]; dup {
						c.Controls[i].Valid = c.Controls[i].Valid || valid
						continue
					}
					seen[ct.Key] = len(c.Controls)
					c.Controls = append(c.Controls, a360Control{Key: ct.Key, Title: ct.Title, Effectiveness: ct.Effectiveness, Valid: valid})
				}
			}
		}
		for _, ct := range c.Controls {
			if !ct.Valid {
				c.Invalid++
			}
		}
		slices.SortStableFunc(c.Controls, func(a, b a360Control) int {
			if a.Valid != b.Valid {
				if !a.Valid {
					return -1
				}
				return 1
			}
			return 0
		})
		if len(c.Controls) > 6 {
			c.Controls = c.Controls[:6]
		}
		out.Compliance = c
		if c.Invalid > 0 {
			b.add(SummaryAction{Kind: "controls_invalid", Count: c.Invalid, Tab: "details"})
		}
		if c.Gaps > 0 && c.Invalid == 0 {
			b.add(SummaryAction{Kind: "compliance_gap", Count: c.Gaps, Tab: "details"})
		}
	}
	return nil
}

// openRisks riempie i rischi aperti legati all'applicazione (i primi cinque, prima quelli oltre soglia) e segna «risk_over» se ce n'è uno.
func (b *app360) openRisks() error {
	ctx, tx, actor, el, out, s := b.ctx, b.tx, b.actor, b.el, b.out, b.s
	reg, err := s.Risk.Risks(ctx, tx, actor, risk.RiskFilter{Target: el.Key, Linked: true})
	if ok, e := soft(err); e != nil {
		return e
	} else if ok {
		for _, it := range reg.Items {
			if !isOpenCat(it.PhaseCategory) {
				continue
			}
			out.RisksOpen++
			x := sumRisk{Key: it.Key, Title: it.Title, Phase: it.Phase, Via: el.Key}
			if x.NoAccess, err = s.briefOnly(ctx, tx, actor, risk.RiskType, it.ID); err != nil {
				return err
			}
			sc := it.Residual
			if sc == nil {
				sc = it.Inherent
			}
			if sc != nil {
				x.Band, x.Tone, x.Over = sc.BandName, sc.Tone, sc.Over
			}
			out.Risks = append(out.Risks, x)
		}
		slices.SortStableFunc(out.Risks, func(a, b sumRisk) int {
			if a.Over != b.Over {
				if a.Over {
					return -1
				}
				return 1
			}
			return 0
		})
		if len(out.Risks) > 5 {
			out.Risks = out.Risks[:5]
		}
		for _, x := range out.Risks {
			if x.Over {
				b.add(SummaryAction{Kind: "risk_over", Detail: x.Key + " " + x.Title})
				break
			}
		}
	}
	return nil
}

// openIncidents conta gli incidenti aperti dell'applicazione che chi guarda può leggere almeno in breve e ne tiene i primi quattro.
func (b *app360) openIncidents() error {
	ctx, tx, actor, el, out, s := b.ctx, b.tx, b.actor, b.el, b.out, b.s
	incs, err := risk.IncidentsOnApplication(ctx, tx, el.ID)
	if err != nil {
		return err
	}
	for _, ir := range incs {
		if !isOpenCat(ir.Incident.StateCategory) {
			continue
		}
		// Gli incidenti dell'applicazione si vedono in breve anche senza leggere gli incidenti.
		if ok, err := s.Engine.CanRead(ctx, tx, actor.Brief(), ir.ID); err != nil {
			return err
		} else if !ok {
			continue
		}
		out.IncidentsOpen++
		if len(out.Incidents) < 4 {
			if ir.Incident.NoAccess, err = s.briefOnly(ctx, tx, actor, risk.IncidentType, ir.ID); err != nil {
				return err
			}
			out.Incidents = append(out.Incidents, ir.Incident)
		}
	}
	if out.IncidentsOpen > 0 {
		b.add(SummaryAction{Kind: "incident_open", Count: out.IncidentsOpen, Detail: out.Incidents[0].Key + " " + out.Incidents[0].Title})
	}
	return nil
}

// documents riempie i primi cinque documenti collegati all'applicazione.
func (b *app360) documents() error {
	ctx, tx, actor, el, out, s := b.ctx, b.tx, b.actor, b.el, b.out, b.s
	docs, err := s.Knowledge.Documents(ctx, tx, actor, el.ID)
	if ok, e := soft(err); e != nil {
		return e
	} else if ok {
		for _, d := range docs {
			if len(out.Documents) < 5 {
				out.Documents = append(out.Documents, a360Doc{Key: d.Key, Title: d.Title, Space: d.SpaceName, Controlled: d.Controlled})
			}
		}
	}
	return nil
}

func (s *Server) buildApplication360(ctx context.Context, p *auth.Principal, actor engine.Actor, tx pgx.Tx, ref string) (*a360Out, error) {
	el, err := s.Engine.Get(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	if el.TypeKey != architecture.AppType {
		return nil, engine.InvalidCode("validation.default_tab.view360_application", "ref", "la vista 360 è di un'applicazione")
	}
	off, err := s.ModulesOff(ctx, p.TenantID)
	if err != nil {
		return nil, err
	}
	out := &a360Out{Key: el.Key, ID: el.ID, Owners: []a360Owner{}, Actions: []SummaryAction{}, Requests: []a360Impact{}, Risks: []sumRisk{},
		Incidents: []a360Incident{}, Documents: []a360Doc{}}
	// Riunita in un'altra applicazione: i suoi servizi sono là, e anche ciò che c'è da fare su di loro.
	joined, err := architecture.IsJoined(ctx, tx, el.ID)
	if err != nil {
		return nil, err
	}
	b := &app360{s: s, ctx: ctx, tx: tx, actor: actor, el: el, out: out, joined: joined}

	b.owners()

	if !off["architecture"] {
		if err := b.dependencies(); err != nil {
			return nil, err
		}
	}

	if err := b.openImpacts(); err != nil {
		return nil, err
	}

	if !off["devsecops"] && s.DevSecOps != nil {
		if err := b.devsecops(); err != nil {
			return nil, err
		}
	}

	if !off["grc"] && s.GRC != nil {
		out.HasCompliance = true
		if err := b.compliance(); err != nil {
			return nil, err
		}
		out.HasRisks, out.HasIncidents = true, true
		if s.Risk != nil {
			if err := b.openRisks(); err != nil {
				return nil, err
			}
			if err := b.openIncidents(); err != nil {
				return nil, err
			}
		}
	}

	if !off["knowledge"] && s.Knowledge != nil {
		out.HasDocuments = true
		if err := b.documents(); err != nil {
			return nil, err
		}
	}
	return out, nil
}
