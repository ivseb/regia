// Package sendback è il «non fattibile così» del progetto che torna alla richiesta, e la chiusura che
// restituisce il budget non impegnato.
//
// Quando una valutazione del progetto (o di un suo work package) dice che così non si può fare, il PM
// riporta la richiesta al business con l'esito, la motivazione, i vincoli e le alternative. La richiesta
// passa, con un passaggio di sistema tracciato, nella fase di ritorno (impostazione del demand
// return_phase; per le organizzazioni nuove la fase «Da ridecidere» del processo di partenza). Il progetto
// resta dov'è: la sua scheda dice «in attesa della decisione del business».
//
// Il business decide dal portale: prosegue con un'alternativa (la richiesta torna dov'era), chiede una
// variazione (più soldi, che si firmano sul budget mentre la richiesta prosegue, o più giorni, che chi guida
// il progetto mette nel piano) oppure chiude (il progetto si annulla, la richiesta si chiude e il budget non
// impegnato torna al padre, con movimenti «return»).
//
// Chiudere un progetto che ha una richiesta lo decide il business, se l'organizzazione non sceglie altro: chi
// guida il progetto lo propone con lo stesso giro (who_closes.go).
package sendback

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/finance"
	"regia/internal/modules/projects"
	"regia/internal/modules/sendback/internal/sendbacksql"
	"regia/internal/platform/audit"
	"regia/internal/platform/sqlval"
)

const (
	// RequestType è il tipo della richiesta che torna al business.
	RequestType = "business_request"
	// DefaultReturnPhase: la fase di ritorno del processo di partenza delle organizzazioni nuove.
	DefaultReturnPhase = "Da ridecidere"

	// StatusOpen: il ritorno aspetta la decisione del business.
	StatusOpen = "open"
	// StatusProceed: il business ha deciso di proseguire.
	StatusProceed = "proceed"
	// StatusVariation: il business ha deciso di proseguire con una variazione di budget o di tempi.
	StatusVariation = "variation"
	// StatusClosed: il business ha deciso di chiudere.
	StatusClosed = "closed"

	// DecisionProceed è la decisione «proseguire» (con un'alternativa scelta).
	DecisionProceed = "proceed"
	// DecisionVariation è la decisione «proseguire con una variazione» di budget o di giorni.
	DecisionVariation = "variation"
	// DecisionClose è la decisione «chiudere»: richiede sempre una motivazione.
	DecisionClose = "close"

	maxAlternatives = 10
	maxText         = 4000
	maxAltText      = 500
)

var businessRoles = []string{"requester", "sponsor", "business_owner"}

// Service è il modulo del ritorno al business e della chiusura del progetto con la restituzione del budget non
// impegnato (per questo usa anche la finanza).
type Service struct {
	eng *engine.Service
	fin *finance.Service
	// money porta alla firma i soldi in più; nil = la richiesta torna in approvazione.
	money MoneyAsker
}

// MoneyAsk sono i soldi in più chiesti dal business quando il progetto torna alla richiesta.
type MoneyAsk struct {
	ReturnID, ProjectID, RequestID, Reason string
	Cents                                  int64
	Days                                   int
}

// MoneyAsker prepara la nuova versione del budget e la manda alla firma; falso se non c'è un budget da rivedere.
type MoneyAsker interface {
	AskMoney(ctx context.Context, tx pgx.Tx, actor engine.Actor, in MoneyAsk) (bool, error)
}

// New crea il servizio sopra il motore e la finanza, di cui usa le anteprime e le restituzioni di budget.
func New(eng *engine.Service, fin *finance.Service, money MoneyAsker) *Service {
	s := &Service{eng: eng, fin: fin, money: money}
	if eng != nil {
		eng.OnPhasesRenamed(s.phasesRenamed)
	}
	return s
}

func sysActor(a engine.Actor) engine.Actor {
	s := a
	s.Permissions = append(slices.Clone(a.Permissions), "element.read", "element.write")
	return s
}

// ---------------------------------------------------------------------
// Impostazioni

// Settings: la fase di ritorno del processo della richiesta.
type Settings struct {
	// ReturnPhase: quella scelta in configurazione (vuota = non scelta).
	ReturnPhase string `json:"return_phase"`
	// Effective: la fase che si userebbe adesso (la scelta, o «Da ridecidere» se il processo ce l'ha); vuota = non configurato.
	Effective  string   `json:"effective_phase"`
	Configured bool     `json:"configured"`
	Phases     []string `json:"phases"` // le fasi del processo della richiesta, tra cui scegliere
	// BusinessCloses: la chiusura di un progetto che ha una richiesta la decide il business.
	BusinessCloses bool `json:"business_closes"`
}

func (s *Service) requestPhases(ctx context.Context, tx pgx.Tx) ([]string, error) {
	t, err := engine.LoadType(ctx, tx, RequestType)
	if errors.Is(err, engine.ErrNotFound) {
		return []string{}, nil
	}
	if err != nil {
		return nil, err
	}
	out := []string{}
	for _, st := range t.States {
		out = append(out, st.Name)
	}
	return out, nil
}

// GetSettings dà le impostazioni del ritorno: la fase di ritorno configurata (vuota se non c'è), quella in
// vigore e le fasi del processo della richiesta tra cui scegliere.
func (s *Service) GetSettings(ctx context.Context, tx pgx.Tx) (*Settings, error) {
	st := &Settings{BusinessCloses: true}
	row, err := sendbacksql.New(tx).ReturnSettings(ctx)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	if err == nil {
		st.ReturnPhase, st.BusinessCloses = sqlval.Deref(row.ReturnPhase), row.BusinessCloses
	}
	if st.Phases, err = s.requestPhases(ctx, tx); err != nil {
		return nil, err
	}
	st.Effective = effective(st.ReturnPhase, st.Phases)
	st.Configured = st.Effective != ""
	return st, nil
}

func effective(chosen string, phases []string) string {
	find := func(n string) string {
		for _, p := range phases {
			if strings.EqualFold(p, n) {
				return p
			}
		}
		return ""
	}
	if chosen != "" {
		return find(chosen)
	}
	return find(DefaultReturnPhase)
}

// PutSettings salva la fase di ritorno (vuota = si torna al comportamento di partenza). Chi configura i processi.
func (s *Service) PutSettings(ctx context.Context, tx pgx.Tx, a engine.Actor, phase string) (*Settings, error) {
	if err := engine.RequireConfigure(ctx, tx, a, engine.AreaProcesses, "", ""); err != nil {
		return nil, err
	}
	phase = strings.TrimSpace(phase)
	if phase != "" {
		phases, err := s.requestPhases(ctx, tx)
		if err != nil {
			return nil, err
		}
		if effective(phase, phases) == "" {
			// I parametri dell'errore sono liberi: li legge il catalogo di traduzione.
			return nil, engine.InvalidParams("validation.sendback.phase_unknown", "return_phase", map[string]any{"phase": phase},
				"la fase «%s» non esiste nel processo della richiesta", phase)
		}
	}
	if err := sendbacksql.New(tx).SaveReturnPhase(ctx, sendbacksql.SaveReturnPhaseParams{ReturnPhase: sqlval.OptionalString(phase), UpdatedBy: sqlval.OptionalString(a.MemberID)}); err != nil {
		return nil, err
	}
	if err := recordSettings(ctx, tx, a, settingsAudit{ReturnPhase: phase}); err != nil {
		return nil, err
	}
	return s.GetSettings(ctx, tx)
}

func memberOf(a engine.Actor) *string { return sqlval.OptionalString(a.MemberID) }

func recordSettings(ctx context.Context, tx pgx.Tx, a engine.Actor, payload any) error {
	return audit.AppendPayload(ctx, tx, audit.Event{Action: "demand.settings", EntityType: "demand_settings", EntityID: "",
		ActorAccountID: a.AccountID, ActorMemberID: a.MemberID, IP: a.IP}, payload)
}

// ---------------------------------------------------------------------
// Tipi

// Alternative: una strada proposta, con costo e tempo facoltativi.
type Alternative struct {
	Text      string `json:"text"`
	CostCents *int64 `json:"cost_cents"`
	Days      *int   `json:"days"`
}

// Variation: la variazione chiesta dal business.
type Variation struct {
	ExtraBudgetCents int64  `json:"extra_budget_cents"`
	ExtraDays        int    `json:"extra_days"`
	Note             string `json:"note"`
	EstimateBefore   *int64 `json:"estimate_before_cents,omitempty"`
}

// ReviewRef: la valutazione da cui nasce il ritorno.
type ReviewRef struct {
	ID           string `json:"id"`
	Key          string `json:"key"`
	Title        string `json:"title"`
	OutcomeLabel string `json:"outcome_label"`
	Note         string `json:"note"`
}

// Return è un ritorno alla richiesta.
type Return struct {
	ID                string        `json:"id"`
	ProjectID         string        `json:"project_id"`
	ProjectKey        string        `json:"project_key"`
	ProjectTitle      string        `json:"project_title"`
	RequestID         string        `json:"request_id"`
	RequestKey        string        `json:"request_key"`
	RequestTitle      string        `json:"request_title"`
	Review            *ReviewRef    `json:"review,omitempty"`
	Outcome           string        `json:"outcome"`
	Reason            string        `json:"reason"`
	Constraints       string        `json:"constraints"`
	Alternatives      []Alternative `json:"alternatives"`
	FromPhase         string        `json:"from_phase"`
	ToPhase           string        `json:"to_phase"`
	Status            string        `json:"status"`
	CreatedBy         string        `json:"created_by"`
	CreatedAt         time.Time     `json:"created_at"`
	DecidedBy         string        `json:"decided_by,omitempty"`
	DecidedAt         *time.Time    `json:"decided_at,omitempty"`
	DecisionNote      string        `json:"decision_note"`
	ChosenAlternative *int          `json:"chosen_alternative"`
	Variation         *Variation    `json:"variation,omitempty"`
}

// returnOf legge una riga della tabella dei ritorni; l'identificativo della valutazione si risolve a parte.
func returnOf(r sendbacksql.ReturnByIDRow) (Return, error) {
	out := Return{ID: r.ID, ProjectID: r.ProjectID, ProjectKey: r.ProjectKey, ProjectTitle: r.ProjectTitle, RequestID: r.RequestID,
		RequestKey: r.RequestKey, RequestTitle: r.RequestTitle, Outcome: r.Outcome, Reason: r.Reason, Constraints: r.ConstraintsText,
		FromPhase: r.FromPhase, ToPhase: r.ToPhase, Status: r.Status, CreatedBy: r.CreatedBy, CreatedAt: r.CreatedAt, DecidedBy: r.DecidedBy,
		DecidedAt: r.DecidedAt, DecisionNote: r.DecisionNote}
	if r.ChosenAlternative != nil {
		c := int(*r.ChosenAlternative)
		out.ChosenAlternative = &c
	}
	if err := json.Unmarshal(r.Alternatives, &out.Alternatives); err != nil {
		return out, err
	}
	if out.Alternatives == nil {
		out.Alternatives = []Alternative{}
	}
	if len(r.Variation) > 0 {
		out.Variation = &Variation{}
		if err := json.Unmarshal(r.Variation, out.Variation); err != nil {
			return out, err
		}
	}
	return out, nil
}

// withReviews converte le righe dei ritorni e vi aggiunge la valutazione da cui nascono.
func (s *Service) withReviews(ctx context.Context, tx pgx.Tx, rows []sendbacksql.ReturnByIDRow) ([]Return, error) {
	out := make([]Return, len(rows))
	for i, row := range rows {
		r, err := returnOf(row)
		if err != nil {
			return nil, err
		}
		// Un progetto o una richiesta riservati, per chi non li vede, restano senza nome.
		if r.ProjectKey == "" {
			r.ProjectTitle = engine.ConfLabel(ctx)
		}
		if r.RequestKey == "" {
			r.RequestTitle = engine.ConfLabel(ctx)
		}
		out[i] = r
	}
	q := sendbacksql.New(tx)
	for i, row := range rows {
		if row.ReviewID == nil {
			continue
		}
		rv, err := q.ReturnReview(ctx, *row.ReviewID)
		if err == nil {
			out[i].Review = &ReviewRef{ID: *row.ReviewID, Key: rv.Key, Title: rv.Title, OutcomeLabel: rv.OutcomeLabel, Note: rv.DecisionNote}
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
	}
	return out, nil
}

func (s *Service) returnByID(ctx context.Context, tx pgx.Tx, id string) ([]Return, error) {
	rows, err := sendbacksql.New(tx).ReturnByID(ctx, id)
	if err != nil {
		return nil, err
	}
	return s.withReviews(ctx, tx, rows)
}

func (s *Service) returnsOfRequest(ctx context.Context, tx pgx.Tx, requestID string) ([]Return, error) {
	rows, err := sendbacksql.New(tx).ReturnsOfRequest(ctx, requestID)
	if err != nil {
		return nil, err
	}
	conv := make([]sendbacksql.ReturnByIDRow, len(rows))
	for i, r := range rows {
		conv[i] = sendbacksql.ReturnByIDRow(r)
	}
	return s.withReviews(ctx, tx, conv)
}

func (s *Service) openReturnsOfRequest(ctx context.Context, tx pgx.Tx, requestID string) ([]Return, error) {
	rows, err := sendbacksql.New(tx).OpenReturnsOfRequest(ctx, requestID)
	if err != nil {
		return nil, err
	}
	conv := make([]sendbacksql.ReturnByIDRow, len(rows))
	for i, r := range rows {
		conv[i] = sendbacksql.ReturnByIDRow(r)
	}
	return s.withReviews(ctx, tx, conv)
}

func (s *Service) returnsOfProject(ctx context.Context, tx pgx.Tx, projectID string) ([]Return, error) {
	rows, err := sendbacksql.New(tx).ReturnsOfProject(ctx, projectID)
	if err != nil {
		return nil, err
	}
	conv := make([]sendbacksql.ReturnByIDRow, len(rows))
	for i, r := range rows {
		conv[i] = sendbacksql.ReturnByIDRow(r)
	}
	return s.withReviews(ctx, tx, conv)
}

// ---------------------------------------------------------------------
// Permessi

func (s *Service) canReturn(ctx context.Context, tx pgx.Tx, a engine.Actor, projectID string) (bool, error) {
	if engine.ActsAsAdmin(a) || a.Has(projects.PermPlan) {
		return true, nil
	}
	return engine.HasRoleWith(ctx, tx, projectID, a.MemberID, engine.CapPlans)
}

// canClose: chiudere con la restituzione del budget; oltre a chi può riportare, la finanza.
func (s *Service) canClose(ctx context.Context, tx pgx.Tx, a engine.Actor, projectID string) (bool, error) {
	if a.Has("finance.write") {
		return true, nil
	}
	return s.canReturn(ctx, tx, a, projectID)
}

// canFree: a progetto annullato, i soldi fermi sulla richiesta li libera (o propone di liberarli) anche chi la cura.
func (s *Service) canFree(ctx context.Context, tx pgx.Tx, a engine.Actor, pj *engine.Element, reqs []projectRequest) (bool, error) {
	if ok, err := s.canClose(ctx, tx, a, pj.ID); err != nil || ok || !leftBehind(pj, reqs) {
		return ok, err
	}
	for _, r := range reqs {
		if r.carries && open(r.Element) {
			if ok, err := engine.HasRoleWith(ctx, tx, r.ID, a.MemberID, engine.CapEditsDemand); err != nil || ok {
				return ok, err
			}
		}
	}
	return false, nil
}

// canDecide: il business della richiesta (chi l'ha aperta, richiedente, sponsor, responsabile di business) e chi amministra.
func (s *Service) canDecide(ctx context.Context, tx pgx.Tx, a engine.Actor, req *engine.Element) (bool, bool, error) {
	if req.ReporterID != nil && *req.ReporterID == a.MemberID && a.MemberID != "" {
		return true, false, nil
	}
	if ok, err := engine.HasRole(ctx, tx, req.ID, a.MemberID, businessRoles); err != nil || ok {
		return ok, false, err
	}
	return engine.ActsAsAdmin(a), engine.ActsAsAdmin(a), nil
}

func (s *Service) project(ctx context.Context, tx pgx.Tx, a engine.Actor, ref string) (*engine.Element, error) {
	el, err := s.eng.Get(ctx, tx, a, ref)
	if err != nil {
		return nil, err
	}
	if el.TypeKey != projects.TypeProject {
		return nil, engine.ErrNotFound
	}
	return el, nil
}

// projectRequest: una richiesta del progetto, come elemento letto dal sistema.
type projectRequest struct {
	*engine.Element
	// carries: il progetto porta budget e interventi della richiesta (un progetto aggiuntivo no).
	carries bool
	// othersOpen: la richiesta ha un altro progetto in lavorazione, quindi non finisce con questo.
	othersOpen bool
}

func (r projectRequest) ref() RequestRef {
	return RequestRef{ID: r.ID, Key: r.Key, Title: r.Title, Phase: r.State, Open: open(r.Element), StaysOpen: open(r.Element) && r.othersOpen}
}

// requestsOf: le richieste del progetto.
func (s *Service) requestsOf(ctx context.Context, tx pgx.Tx, projectID string) ([]projectRequest, error) {
	rows, err := sendbacksql.New(tx).RequestsOfProject(ctx, projectID)
	if err != nil {
		return nil, err
	}
	out := []projectRequest{}
	for _, row := range rows {
		el, err := s.eng.Get(ctx, tx, engine.SystemReader, row.RequestID)
		if errors.Is(err, engine.ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		out = append(out, projectRequest{Element: el, carries: row.CarriesRequestScope, othersOpen: row.OthersOpen})
	}
	return out, nil
}

func open(el *engine.Element) bool {
	return el.StateCategory != "done" && el.StateCategory != "cancelled"
}

// ---------------------------------------------------------------------
// Stato nel progetto

// Proposal: una valutazione del progetto o di un suo work package che chiude in negativo e non è ancora tornata alla richiesta.
type Proposal struct {
	ReviewID     string `json:"review_id"`
	Key          string `json:"key"`
	Title        string `json:"title"`
	OutcomeLabel string `json:"outcome_label"`
	Note         string `json:"note"`
	WorkPackage  bool   `json:"work_package"`
}

// RequestRef: una richiesta del progetto.
type RequestRef struct {
	ID    string `json:"id"`
	Key   string `json:"key"`
	Title string `json:"title"`
	Phase string `json:"phase"`
	Open  bool   `json:"open"`
	// StaysOpen: chiuso il progetto, la richiesta va avanti con gli altri suoi progetti.
	StaysOpen bool `json:"stays_open"`
}

// ProjectState è ciò che la scheda del progetto mostra.
type ProjectState struct {
	ProjectID string       `json:"project_id"`
	Requests  []RequestRef `json:"requests"`
	// Configured: c'è una fase di ritorno; senza, l'azione dice perché non si può (ReturnPhase vuota).
	Configured  bool   `json:"configured"`
	ReturnPhase string `json:"return_phase"`
	CanReturn   bool   `json:"can_return"`
	CanClose    bool   `json:"can_close"`
	// Close: se la chiusura la fa chi guarda o la decide il business.
	Close CloseMode `json:"close"`
	// ProjectOpen: il progetto non è chiuso né annullato.
	ProjectOpen bool `json:"project_open"`
	// MoneyHeld: il progetto è annullato, ma la richiesta di cui portava i soldi è ancora aperta e li tiene fermi.
	MoneyHeld bool `json:"money_held"`
	// PlanDays: i giorni in più dati dal business che il piano non ha ancora.
	PlanDays []PlanDays `json:"plan_days"`
	// Waiting: c'è un ritorno aperto, «in attesa della decisione del business».
	Waiting   *Return    `json:"waiting"`
	History   []Return   `json:"history"`
	Proposals []Proposal `json:"proposals"`
	// BudgetReturns: restituzioni già fatte (solo a chi vede la finanza).
	BudgetReturns []finance.ProjectReturnRecord `json:"budget_returns"`
}

// State dà lo stato del ritorno di un progetto: richieste collegate, ritorno in attesa e storico, proposte
// dalle valutazioni negative e, per chi può chiudere, i ritorni di budget. CanReturn e CanClose dicono cosa
// può fare chi legge.
func (s *Service) State(ctx context.Context, tx pgx.Tx, a engine.Actor, ref string) (*ProjectState, error) {
	pj, err := s.project(ctx, tx, a, ref)
	if err != nil {
		return nil, err
	}
	st := &ProjectState{ProjectID: pj.ID, Requests: []RequestRef{}, History: []Return{}, Proposals: []Proposal{}, BudgetReturns: []finance.ProjectReturnRecord{},
		ProjectOpen: open(pj)}
	if st.CanReturn, err = s.canReturn(ctx, tx, a, pj.ID); err != nil {
		return nil, err
	}
	reqs, err := s.requestsOf(ctx, tx, pj.ID)
	if err != nil {
		return nil, err
	}
	if st.CanClose, err = s.canFree(ctx, tx, a, pj, reqs); err != nil {
		return nil, err
	}
	for _, r := range reqs {
		st.Requests = append(st.Requests, r.ref())
	}
	if st.Close, err = s.closeMode(ctx, tx, a, reqs); err != nil {
		return nil, err
	}
	st.MoneyHeld = leftBehind(pj, reqs)
	if st.PlanDays, err = planDays(ctx, tx, pj.ID); err != nil {
		return nil, err
	}
	set, err := s.GetSettings(ctx, tx)
	if err != nil {
		return nil, err
	}
	st.Configured, st.ReturnPhase = set.Configured, set.Effective
	rets, err := s.returnsOfProject(ctx, tx, pj.ID)
	if err != nil {
		return nil, err
	}
	for i := range rets {
		if rets[i].Status == StatusOpen && st.Waiting == nil {
			st.Waiting = &rets[i]
		} else {
			st.History = append(st.History, rets[i])
		}
	}
	if st.CanReturn || st.CanClose {
		props, err := sendbacksql.New(tx).NegativeReviewProposals(ctx, pj.ID)
		if err != nil {
			return nil, err
		}
		for _, p := range props {
			st.Proposals = append(st.Proposals, Proposal{ReviewID: p.ReviewID, Key: p.Key, Title: p.Title, OutcomeLabel: p.OutcomeLabel, Note: p.DecisionNote, WorkPackage: p.WorkPackage})
		}
		if st.CanClose {
			if st.BudgetReturns, err = s.fin.ProjectReturns(ctx, tx, pj.ID); err != nil {
				return nil, err
			}
		}
	}
	return st, nil
}
