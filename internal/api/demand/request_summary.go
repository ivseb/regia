package demand

import (
	"context"
	"net/http"
	"strings"
	"time"

	pgx "github.com/jackc/pgx/v5"

	financehttp "regia/internal/api/finance"
	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/demand"
	"regia/internal/modules/portfolio"
	"regia/internal/platform/auth"
)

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
	// Campaign e Race: la campagna che decide chi entra e che cosa ha dato a questa richiesta.
	Campaign *portfolio.Campaign `json:"campaign,omitempty"`
	Race     *portfolio.Race     `json:"race,omitempty"`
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
	Budget *sumBudget `json:"budget"`
	// Questions: le domande della richiesta; EstimateCheck: a che punto è la verifica della stima.
	Questions     demand.Questions     `json:"questions"`
	EstimateCheck demand.EstimateCheck `json:"estimate_check"`
	// Origin: la Discovery da cui è nata, se chi guarda può aprirla.
	Origin      *demand.Origin      `json:"origin,omitempty"`
	BudgetCheck *engine.BudgetCheck `json:"budget_check"`
}

// requestSummary restituisce la sintesi della richiesta: fase, giorni nella fase, impatti, budget e ciò che manca per proseguire.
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

// summaryMissingScoreAndEstimate segna come mancanti il punteggio e la stima di una richiesta aperta.
func summaryMissingScoreAndEstimate(out *requestSummaryOut, dv *demand.View, closed, scoreOptional bool) {
	if out.Score == nil || out.Score.Value == nil {
		if !closed && !scoreOptional {
			out.Missing = append(out.Missing, SummaryAction{Kind: "score", Tab: "details"})
		}
	}
	if !closed && dv.EstimateLowCents == nil && dv.EstimateHighCents == nil {
		out.Missing = append(out.Missing, SummaryAction{Kind: "estimate", Tab: "details"})
	}
}

// summaryQuestions aggiunge le domande e la verifica della stima. Ciò che aspetta una persona è fra le cose che mancano, ma
// non ferma la richiesta: se la ferma, lo dice il controllo del processo.
func (s *Server) summaryQuestions(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, closed bool, out *requestSummaryOut) (err error) {
	if out.Questions, err = s.Demand.QuestionsOf(ctx, tx, actor, el); err != nil {
		return err
	}
	if out.EstimateCheck, err = s.Demand.EstimateCheckOf(ctx, tx, actor, el); err != nil || closed {
		return err
	}
	// Si chiede solo quando c'è chi può farlo: un ruolo rimasto vuoto non è una mancanza della richiesta.
	if c := out.EstimateCheck; c.Waiting() && c.Proposal != nil {
		out.Missing = append(out.Missing, SummaryAction{Kind: "estimate_proposal", Tab: "summary", Who: c.Proposal.Who, Mine: c.Proposal.Mine})
	} else if c.Waiting() && c.Who != "" {
		out.Missing = append(out.Missing, SummaryAction{Kind: "estimate_check", Tab: "summary", Who: c.Who, Mine: c.Mine})
	}
	if n := out.Questions.Open(); n > 0 {
		mine := false
		for _, q := range out.Questions.Items {
			mine = mine || q.Mine && q.AnsweredAt == nil
		}
		out.Missing = append(out.Missing, SummaryAction{Kind: "questions", Tab: "summary", Count: n, Mine: mine})
	}
	return nil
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
	optional := led
	if !optional {
		// Il punteggio lo dà chi segue il portafoglio, quando la richiesta gli arriva: a chi la sta scrivendo non manca.
		if optional, err = s.Engine.InInitialPhase(ctx, tx, el); err != nil {
			return nil, err
		}
	}
	summaryMissingScoreAndEstimate(out, dv, closed, optional)
	if err := s.summaryQuestions(ctx, tx, actor, el, closed, out); err != nil {
		return nil, err
	}
	if !off["discovery"] {
		if out.Origin, err = demand.OriginOf(ctx, tx, el.ID); err != nil {
			return nil, err
		}
	}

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
