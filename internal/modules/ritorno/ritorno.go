// Package ritorno è il «non fattibile così» del progetto che torna alla richiesta, e la chiusura che
// restituisce il budget non impegnato.
//
// Quando una valutazione del progetto (o di un suo work package) dice che così non si può fare, il PM
// riporta la richiesta al business con l'esito, la motivazione, i vincoli e le alternative. La richiesta
// passa, con un passaggio di sistema tracciato, nella fase di ritorno (impostazione del demand
// return_phase; per le organizzazioni nuove la fase «Da ridecidere» del processo di partenza). Il progetto
// resta dov'è: la sua scheda dice «in attesa della decisione del business».
//
// Il business decide dal portale: prosegue con un'alternativa (la richiesta torna dov'era), chiede una
// variazione (più budget o più tempo: la richiesta torna in Approvazione) oppure chiude (il progetto si
// annulla, la richiesta si chiude e il budget non impegnato torna al padre, con movimenti «return»).
// La chiusura con restituzione si fa anche senza passare dal ritorno.
package ritorno

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/notify"
	"regia/internal/modules/finance"
	"regia/internal/modules/projects"
	"regia/internal/platform/audit"
)

const (
	RequestType = "business_request"
	// DefaultReturnPhase: la fase di ritorno del processo di partenza delle organizzazioni nuove.
	DefaultReturnPhase = "Da ridecidere"

	StatusOpen      = "open"
	StatusProceed   = "proceed"
	StatusVariation = "variation"
	StatusClosed    = "closed"

	DecisionProceed   = "proceed"
	DecisionVariation = "variation"
	DecisionClose     = "close"

	maxAlternatives = 10
	maxText         = 4000
	maxAltText      = 500
)

var planRoles = []string{"project_manager", "pmo"}
var businessRoles = []string{"requester", "sponsor", "business_owner"}

type Service struct {
	eng *engine.Service
	fin *finance.Service
}

func New(eng *engine.Service, fin *finance.Service) *Service { return &Service{eng: eng, fin: fin} }

func sysActor(a engine.Actor) engine.Actor {
	s := a
	s.Permissions = append(slices.Clone(a.Permissions), "element.read", "element.write")
	return s
}

func nullable(s string) any {
	if s == "" {
		return nil
	}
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

func (s *Service) GetSettings(ctx context.Context, tx pgx.Tx) (*Settings, error) {
	st := &Settings{}
	var p *string
	if err := tx.QueryRow(ctx, "select return_phase from demand_settings").Scan(&p); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	if p != nil {
		st.ReturnPhase = *p
	}
	var err error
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
			return nil, engine.InvalidParams("validation.ritorno.phase_unknown", "return_phase", map[string]any{"phase": phase},
				"la fase «%s» non esiste nel processo della richiesta", phase)
		}
	}
	if _, err := tx.Exec(ctx, `insert into demand_settings (tenant_id, return_phase, updated_by, updated_at) values (app_tenant(), $1, $2, now())
		on conflict (tenant_id) do update set return_phase = excluded.return_phase, updated_by = excluded.updated_by, updated_at = now()`,
		nullable(phase), nullable(a.MemberID)); err != nil {
		return nil, err
	}
	if err := audit.Append(ctx, tx, audit.Event{Action: "demand.settings", EntityType: "demand_settings", EntityID: "",
		ActorAccountID: a.AccountID, ActorMemberID: a.MemberID, IP: a.IP, Payload: map[string]any{"return_phase": phase}}); err != nil {
		return nil, err
	}
	return s.GetSettings(ctx, tx)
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

const returnSelect = `select d.id::text, d.project_id::text, coalesce(p.ref, ''), p.title, d.request_id::text, coalesce(q.ref, ''), q.title,
	d.review_id::text, d.outcome, d.reason, d.constraints_text, d.alternatives, d.from_phase, d.to_phase, d.status,
	coalesce(cm.display_name, ''), d.created_at, coalesce(dm.display_name, ''), d.decided_at, d.decision_note, d.chosen_alternative, d.variation
	from demand_returns d
	join elements p on p.tenant_id = d.tenant_id and p.id = d.project_id
	join elements q on q.tenant_id = d.tenant_id and q.id = d.request_id
	left join members cm on cm.tenant_id = d.tenant_id and cm.id = d.created_by
	left join members dm on dm.tenant_id = d.tenant_id and dm.id = d.decided_by`

func (s *Service) scanReturns(ctx context.Context, tx pgx.Tx, where string, args ...any) ([]Return, error) {
	rows, err := tx.Query(ctx, returnSelect+" "+where, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Return{}
	var reviewIDs []*string
	for rows.Next() {
		var r Return
		var rev *string
		var alts, vr []byte
		if err := rows.Scan(&r.ID, &r.ProjectID, &r.ProjectKey, &r.ProjectTitle, &r.RequestID, &r.RequestKey, &r.RequestTitle, &rev, &r.Outcome, &r.Reason,
			&r.Constraints, &alts, &r.FromPhase, &r.ToPhase, &r.Status, &r.CreatedBy, &r.CreatedAt, &r.DecidedBy, &r.DecidedAt, &r.DecisionNote,
			&r.ChosenAlternative, &vr); err != nil {
			return nil, err
		}
		if err := jsonUnmarshal(alts, &r.Alternatives); err != nil {
			return nil, err
		}
		if r.Alternatives == nil {
			r.Alternatives = []Alternative{}
		}
		if len(vr) > 0 {
			r.Variation = &Variation{}
			if err := jsonUnmarshal(vr, r.Variation); err != nil {
				return nil, err
			}
		}
		out = append(out, r)
		reviewIDs = append(reviewIDs, rev)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i, id := range reviewIDs {
		if id == nil {
			continue
		}
		var rv ReviewRef
		rv.ID = *id
		err := tx.QueryRow(ctx, `select coalesce(e.ref, ''), e.title, coalesce(r.outcome_label, ''), r.decision_note
			from ext_review r join elements e on e.tenant_id = r.tenant_id and e.id = r.element_id where r.element_id::text = $1`, *id).
			Scan(&rv.Key, &rv.Title, &rv.OutcomeLabel, &rv.Note)
		if err == nil {
			out[i].Review = &rv
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
	}
	return out, nil
}

// ---------------------------------------------------------------------
// Permessi

func (s *Service) canReturn(ctx context.Context, tx pgx.Tx, a engine.Actor, projectID string) (bool, error) {
	if engine.ActsAsAdmin(a) || a.Has(projects.PermPlan) {
		return true, nil
	}
	return engine.HasRole(ctx, tx, projectID, a.MemberID, planRoles)
}

// canClose: chiudere con la restituzione del budget; oltre a chi può riportare, la finanza.
func (s *Service) canClose(ctx context.Context, tx pgx.Tx, a engine.Actor, projectID string) (bool, error) {
	if a.Has("finance.write") {
		return true, nil
	}
	return s.canReturn(ctx, tx, a, projectID)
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

// requestsOf: le richieste del progetto, come elementi letti dal sistema.
func (s *Service) requestsOf(ctx context.Context, tx pgx.Tx, projectID string) ([]*engine.Element, error) {
	rows, err := tx.Query(ctx, "select request_id::text from project_requests where project_id::text = $1 order by created_at", projectID)
	if err != nil {
		return nil, err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}
	out := []*engine.Element{}
	for _, id := range ids {
		el, err := s.eng.Get(ctx, tx, engine.SystemReader, id)
		if errors.Is(err, engine.ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		out = append(out, el)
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
	// ProjectOpen: il progetto non è chiuso né annullato.
	ProjectOpen bool `json:"project_open"`
	// Waiting: c'è un ritorno aperto, «in attesa della decisione del business».
	Waiting   *Return    `json:"waiting"`
	History   []Return   `json:"history"`
	Proposals []Proposal `json:"proposals"`
	// BudgetReturns: restituzioni già fatte (solo a chi vede la finanza).
	BudgetReturns []finance.ProjectReturnRecord `json:"budget_returns"`
}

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
	if st.CanClose, err = s.canClose(ctx, tx, a, pj.ID); err != nil {
		return nil, err
	}
	reqs, err := s.requestsOf(ctx, tx, pj.ID)
	if err != nil {
		return nil, err
	}
	for _, r := range reqs {
		st.Requests = append(st.Requests, RequestRef{ID: r.ID, Key: r.Key, Title: r.Title, Phase: r.State, Open: open(r)})
	}
	set, err := s.GetSettings(ctx, tx)
	if err != nil {
		return nil, err
	}
	st.Configured, st.ReturnPhase = set.Configured, set.Effective
	rets, err := s.scanReturns(ctx, tx, "where d.project_id::text = $1 order by d.created_at desc", pj.ID)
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
		rows, err := tx.Query(ctx, `select r.element_id::text, coalesce(e.ref, ''), e.title, coalesce(r.outcome_label, ''), r.decision_note, r.work_package_id is not null
			from ext_review r join elements e on e.tenant_id = r.tenant_id and e.id = r.element_id
			where r.project_id::text = $1 and r.stage = 'concluded' and r.outcome_polarity = 'negative' and r.superseded_by is null
			  and not exists (select 1 from demand_returns d where d.review_id = r.element_id)
			order by r.decided_at desc nulls last`, pj.ID)
		if err != nil {
			return nil, err
		}
		var p Proposal
		if _, err := pgx.ForEachRow(rows, []any{&p.ReviewID, &p.Key, &p.Title, &p.OutcomeLabel, &p.Note, &p.WorkPackage}, func() error {
			st.Proposals = append(st.Proposals, p)
			return nil
		}); err != nil {
			return nil, err
		}
		if st.CanClose {
			if st.BudgetReturns, err = s.fin.ProjectReturns(ctx, tx, pj.ID); err != nil {
				return nil, err
			}
		}
	}
	return st, nil
}

func jsonUnmarshal(b []byte, v any) error { return json.Unmarshal(b, v) }

var _ = notify.KindPhase
