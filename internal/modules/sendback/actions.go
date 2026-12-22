package sendback

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/notify"
	"regia/internal/modules/finance"
	"regia/internal/modules/projects"
	"regia/internal/modules/sendback/internal/sendbacksql"
	"regia/internal/platform/audit"
	"regia/internal/platform/sqlval"
)

// CreateInput: «riporta alla richiesta».
type CreateInput struct {
	RequestID    string        `json:"request_id"` // se il progetto ha più richieste; vuoto = la prima aperta
	ReviewID     string        `json:"review_id"`  // la valutazione da cui nasce (facoltativa)
	Reason       string        `json:"reason"`
	Constraints  string        `json:"constraints"`
	Alternatives []Alternative `json:"alternatives"`
}

func cleanAlternatives(in []Alternative) ([]Alternative, error) {
	out := []Alternative{}
	for _, x := range in {
		x.Text = strings.TrimSpace(x.Text)
		if x.Text == "" {
			continue
		}
		if len([]rune(x.Text)) > maxAltText {
			return nil, engine.TooLong("alternatives", maxAltText, "ogni alternativa al massimo %d caratteri", maxAltText)
		}
		if x.CostCents != nil && *x.CostCents < 0 {
			return nil, engine.InvalidCode("validation.not_negative", "alternatives", "il costo non può essere negativo")
		}
		if x.Days != nil && *x.Days < 0 {
			return nil, engine.InvalidCode("validation.not_negative", "alternatives", "i giorni non possono essere negativi")
		}
		out = append(out, x)
	}
	if len(out) > maxAlternatives {
		return nil, engine.OutOfRange("alternatives", 0, maxAlternatives, "al massimo %d alternative", maxAlternatives)
	}
	return out, nil
}

// move porta un elemento in una fase con un passaggio di sistema tracciato. Se il processo non lo prevede
// l'errore lo dice in parole (il processo va completato o la fase corretta nelle impostazioni).
func (s *Service) move(ctx context.Context, tx pgx.Tx, a engine.Actor, el *engine.Element, to, comment string) error {
	sp, err := tx.Begin(ctx)
	if err != nil {
		return err
	}
	_, err = s.eng.Transition(ctx, sp, sysActor(a), el.ID, to, comment, engine.TransitionOpts{System: true})
	if err != nil {
		if rb := sp.Rollback(ctx); rb != nil {
			return rb
		}
		var ve *engine.ValidationError
		if errors.As(err, &ve) && ve.Field == "to" {
			return engine.InvalidParams("validation.sendback.transition_missing", "phase", map[string]any{"from": el.State, "to": to},
				"il processo non prevede il passaggio da «%s» a «%s»: aggiungilo (come passaggio di sistema) o scegli un'altra fase", el.State, to)
		}
		return err
	}
	return sp.Commit(ctx)
}

func summary(alts []Alternative) string {
	var b strings.Builder
	for i, x := range alts {
		fmt.Fprintf(&b, "\n%d. %s", i+1, x.Text)
	}
	return b.String()
}

func (s *Service) notifyProject(ctx context.Context, tx pgx.Tx, a engine.Actor, projectID, from, to, category string) error {
	_, err := notify.EmitPayload(ctx, tx, notify.Notice{Kind: notify.KindPhase, ElementID: projectID, ActorID: a.MemberID, Followers: true},
		phaseNotice{From: from, To: to, ToCategory: category, Return: true})
	return err
}

// Create riporta la richiesta al business: «non fattibile così».
func (s *Service) Create(ctx context.Context, tx pgx.Tx, a engine.Actor, ref string, in CreateInput) (*Return, error) {
	pj, err := s.project(ctx, tx, a, ref)
	if err != nil {
		return nil, err
	}
	if ok, err := s.canReturn(ctx, tx, a, pj.ID); err != nil || !ok {
		if err != nil {
			return nil, err
		}
		return nil, engine.ErrForbidden
	}
	if !open(pj) {
		return nil, engine.InvalidCode("validation.sendback.project_closed", "project", "il progetto è già chiuso o annullato")
	}
	if err := cleanReturnText(&in); err != nil {
		return nil, err
	}
	alts, err := cleanAlternatives(in.Alternatives)
	if err != nil {
		return nil, err
	}
	set, err := s.GetSettings(ctx, tx)
	if err != nil {
		return nil, err
	}
	if !set.Configured {
		return nil, engine.InvalidCode("validation.sendback.not_configured", "return_phase",
			"il ritorno alla richiesta non è configurato: nelle impostazioni del demand scegli la fase in cui la richiesta torna al business (nel processo di questa organizzazione non c'è «%s»)", DefaultReturnPhase)
	}
	req, err := s.returnableRequest(ctx, tx, pj.ID, in.RequestID)
	if err != nil {
		return nil, err
	}
	q := sendbacksql.New(tx)
	reviewID, err := s.checkReturnTargets(ctx, q, pj.ID, req.ID, in.ReviewID)
	if err != nil {
		return nil, err
	}
	from := req.State
	if !strings.EqualFold(from, set.Effective) {
		comment := "Non fattibile così: " + in.Reason
		if len(alts) > 0 {
			comment += "\nAlternative:" + summary(alts)
		}
		if err := s.move(ctx, tx, a, req, set.Effective, comment); err != nil {
			return nil, err
		}
	}
	raw, _ := json.Marshal(alts)
	id, err := q.InsertReturn(ctx, sendbacksql.InsertReturnParams{ProjectID: pj.ID, RequestID: req.ID, ReviewID: reviewID, Reason: in.Reason,
		Constraints: in.Constraints, Alternatives: raw, FromPhase: from, ToPhase: set.Effective, CreatedBy: sqlval.OptionalString(a.MemberID)})
	if err != nil {
		return nil, err
	}
	if err := recordReturn(ctx, tx, a, pj, req, id, in.Reason, from, set.Effective, len(alts)); err != nil {
		return nil, err
	}
	rets, err := s.returnByID(ctx, tx, id)
	if err != nil || len(rets) == 0 {
		return nil, err
	}
	return &rets[0], nil
}

// cleanReturnText ripulisce motivo e vincoli e ne controlla presenza e lunghezza.
func cleanReturnText(in *CreateInput) error {
	in.Reason, in.Constraints = strings.TrimSpace(in.Reason), strings.TrimSpace(in.Constraints)
	if in.Reason == "" {
		return engine.Required("reason", "scrivi perché così non si può")
	}
	if len([]rune(in.Reason)) > maxText || len([]rune(in.Constraints)) > maxText {
		return engine.TooLong("reason", maxText, "testo troppo lungo (massimo %d caratteri)", maxText)
	}
	return nil
}

// returnableRequest sceglie la richiesta del progetto a cui tornare (quella indicata o la prima aperta) e controlla che sia aperta.
func (s *Service) returnableRequest(ctx context.Context, tx pgx.Tx, projectID, requestID string) (*engine.Element, error) {
	reqs, err := s.requestsOf(ctx, tx, projectID)
	if err != nil {
		return nil, err
	}
	var req *engine.Element
	for _, r := range reqs {
		if (requestID == "" && open(r)) || (requestID != "" && (r.ID == requestID || r.Key == requestID)) {
			req = r
			break
		}
	}
	if req == nil {
		if requestID != "" {
			return nil, engine.NotFound("request_id", "element", "la richiesta non è di questo progetto")
		}
		return nil, engine.InvalidCode("validation.sendback.no_request", "request_id", "il progetto non ha una richiesta aperta a cui tornare")
	}
	if !open(req) {
		return nil, engine.InvalidCode("validation.sendback.request_closed", "request_id", "la richiesta è già chiusa")
	}
	return req, nil
}

// checkReturnTargets controlla che la richiesta non abbia già un ritorno aperto e che la valutazione indicata sia del progetto.
func (s *Service) checkReturnTargets(ctx context.Context, q *sendbacksql.Queries, projectID, requestID, reviewRef string) (*string, error) {
	dup, err := q.OpenReturnExists(ctx, requestID)
	if err != nil {
		return nil, err
	}
	if dup {
		return nil, engine.InvalidCode("validation.sendback.already_open", "request_id", "la richiesta è già tornata al business e aspetta la sua decisione")
	}
	if reviewRef == "" {
		return nil, nil
	}
	rid, err := q.ReviewOfProject(ctx, sendbacksql.ReviewOfProjectParams{ReviewID: reviewRef, ProjectID: projectID})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, engine.NotFound("review_id", "element", "la valutazione non è di questo progetto")
		}
		return nil, err
	}
	return &rid, nil
}

// recordReturn registra il ritorno nelle attività della richiesta e del progetto e nel registro.
func recordReturn(ctx context.Context, tx pgx.Tx, a engine.Actor, pj, req *engine.Element, id, reason, from, to string, alternatives int) error {
	if err := engine.AddActivity(ctx, tx, req.ID, a.MemberID, "project", "return", returnActivity{ReturnID: id, Project: pj.Key, Reason: reason}, nil); err != nil {
		return err
	}
	if err := engine.AddActivity(ctx, tx, pj.ID, a.MemberID, "project", "return", returnProjectActivity{ReturnID: id, Request: req.Key, Reason: reason}, nil); err != nil {
		return err
	}
	return audit.AppendPayload(ctx, tx, audit.Event{Action: "demand.return", EntityType: RequestType, EntityID: req.ID, ActorAccountID: a.AccountID,
		ActorMemberID: a.MemberID, IP: a.IP}, returnAudit{ReturnID: id, ProjectID: pj.ID, From: from, To: to, Alternatives: alternatives})
}

// ---------------------------------------------------------------------
// Il portale: la decisione del business

// RequestView è il ritorno di una richiesta, visto dal business.
type RequestView struct {
	Return *Return `json:"return"`
	// CanDecide: chi guarda può decidere; ByAdmin: lo farebbe d'ufficio (serve la motivazione).
	CanDecide bool     `json:"can_decide"`
	ByAdmin   bool     `json:"by_admin"`
	Past      []Return `json:"past"`
}

// ForRequest: il ritorno aperto della richiesta (o l'ultimo deciso) e le decisioni passate.
func (s *Service) ForRequest(ctx context.Context, tx pgx.Tx, a engine.Actor, ref string) (*RequestView, error) {
	req, err := s.eng.Get(ctx, tx, a, ref)
	if err != nil {
		return nil, err
	}
	v := &RequestView{Past: []Return{}}
	rets, err := s.returnsOfRequest(ctx, tx, req.ID)
	if err != nil {
		return nil, err
	}
	for i := range rets {
		if v.Return == nil && (rets[i].Status == StatusOpen || i == 0) {
			v.Return = &rets[i]
		} else {
			v.Past = append(v.Past, rets[i])
		}
	}
	if v.Return != nil && v.Return.Status == StatusOpen {
		if v.CanDecide, v.ByAdmin, err = s.canDecide(ctx, tx, a, req); err != nil {
			return nil, err
		}
	}
	return v, nil
}

// chosenIndex porta la posizione dell'alternativa scelta al tipo della colonna: il valore è già stato
// controllato contro l'elenco delle alternative (al massimo maxAlternatives), quindi sta in int32.
func chosenIndex(c *int) *int32 {
	if c == nil {
		return nil
	}
	v := int32(*c)
	return &v
}

// DecideInput: la decisione del business.
type DecideInput struct {
	Decision         string `json:"decision"`    // proceed | variation | close
	Alternative      *int   `json:"alternative"` // per proceed: la posizione (da 0) dell'alternativa scelta
	Note             string `json:"note"`
	ExtraBudgetCents int64  `json:"extra_budget_cents"`
	ExtraDays        int    `json:"extra_days"`
}

// DecideResult: il ritorno deciso e, se si è chiuso, cosa è stato chiuso (senza importi: il business non vede la finanza).
type DecideResult struct {
	Return *Return      `json:"return"`
	Closed *CloseResult `json:"closed,omitempty"`
}

func (s *Service) Decide(ctx context.Context, tx pgx.Tx, a engine.Actor, ref string, in DecideInput) (*DecideResult, error) {
	req, err := s.eng.Get(ctx, tx, a, ref)
	if err != nil {
		return nil, err
	}
	rets, err := s.openReturnsOfRequest(ctx, tx, req.ID)
	if err != nil {
		return nil, err
	}
	if len(rets) == 0 {
		return nil, engine.InvalidCode("validation.sendback.nothing_to_decide", "request", "la richiesta non aspetta nessuna decisione")
	}
	ret := rets[0]
	if err := sendbacksql.New(tx).LockReturn(ctx, ret.ID); err != nil {
		return nil, err
	}
	can, byAdmin, err := s.canDecide(ctx, tx, a, req)
	if err != nil {
		return nil, err
	}
	if !can {
		return nil, engine.ErrForbidden
	}
	in.Note = strings.TrimSpace(in.Note)
	if len([]rune(in.Note)) > maxText {
		return nil, engine.TooLong("note", maxText, "testo troppo lungo (massimo %d caratteri)", maxText)
	}
	if (byAdmin || in.Decision == DecisionClose) && in.Note == "" {
		return nil, engine.Required("note", "scrivi la motivazione della decisione")
	}
	d, err := s.applyDecision(ctx, tx, a, req, &ret, in)
	if err != nil {
		return nil, err
	}
	status, chosen, closed := d.status, d.chosen, d.closed
	rawVar := []byte(nil)
	if d.variation != nil {
		rawVar, _ = json.Marshal(d.variation)
	}
	if err := sendbacksql.New(tx).DecideReturn(ctx, sendbacksql.DecideReturnParams{ID: ret.ID, Status: status, DecidedBy: sqlval.OptionalString(a.MemberID),
		Note: in.Note, ChosenAlternative: chosenIndex(chosen), Variation: rawVar}); err != nil {
		return nil, err
	}
	if err := s.recordDecision(ctx, tx, a, req, &ret, in, byAdmin); err != nil {
		return nil, err
	}
	out, err := s.returnByID(ctx, tx, ret.ID)
	if err != nil || len(out) == 0 {
		return nil, err
	}
	if closed != nil {
		closed.Budget = nil // il business non vede gli importi
	}
	return &DecideResult{Return: &out[0], Closed: closed}, nil
}

// decisionOutcome è l'esito di una decisione del business: stato del ritorno e ciò che la decisione ha prodotto.
type decisionOutcome struct {
	status    string
	chosen    *int
	variation *Variation
	closed    *CloseResult
}

// applyDecision esegue l'effetto della decisione scelta; una decisione non ammessa è un errore.
func (s *Service) applyDecision(ctx context.Context, tx pgx.Tx, a engine.Actor, req *engine.Element, ret *Return, in DecideInput) (decisionOutcome, error) {
	var d decisionOutcome
	var err error
	switch in.Decision {
	case DecisionProceed:
		d.status = StatusProceed
		d.chosen, err = s.decideProceed(ctx, tx, a, req, ret, in)
	case DecisionVariation:
		d.status = StatusVariation
		d.variation, err = s.decideVariation(ctx, tx, a, req, in)
	case DecisionClose:
		d.status = StatusClosed
		d.closed, err = s.decideClose(ctx, tx, a, ret, in.Note)
	default:
		return d, engine.InvalidValue("decision", "decisione non ammessa (proceed, variation, close)")
	}
	return d, err
}

// decideProceed: il business prosegue (con l'alternativa scelta, se ce ne sono) e la richiesta torna alla fase di partenza.
func (s *Service) decideProceed(ctx context.Context, tx pgx.Tx, a engine.Actor, req *engine.Element, ret *Return, in DecideInput) (*int, error) {
	var chosen *int
	if in.Alternative != nil {
		if *in.Alternative < 0 || *in.Alternative >= len(ret.Alternatives) {
			return nil, engine.OutOfRange("alternative", 0, max(len(ret.Alternatives)-1, 0), "alternativa inesistente")
		}
		chosen = in.Alternative
	} else if len(ret.Alternatives) > 0 {
		return nil, engine.Required("alternative", "scegli l'alternativa con cui proseguire")
	}
	comment := "Il business prosegue"
	if chosen != nil {
		comment += " con l'alternativa: " + ret.Alternatives[*chosen].Text
	}
	if err := s.move(ctx, tx, a, req, ret.FromPhase, comment); err != nil {
		return nil, err
	}
	return chosen, nil
}

// decideVariation: il business chiede più budget o più giorni; la richiesta torna in approvazione.
func (s *Service) decideVariation(ctx context.Context, tx pgx.Tx, a engine.Actor, req *engine.Element, in DecideInput) (*Variation, error) {
	if in.ExtraBudgetCents < 0 || in.ExtraDays < 0 {
		return nil, engine.InvalidCode("validation.not_negative", "extra_budget_cents", "la variazione non può essere negativa")
	}
	if in.ExtraBudgetCents == 0 && in.ExtraDays == 0 {
		return nil, engine.Required("extra_budget_cents", "indica quanto budget o quanti giorni in più servono")
	}
	variation := &Variation{ExtraBudgetCents: in.ExtraBudgetCents, ExtraDays: in.ExtraDays, Note: in.Note}
	var before *int64
	if in.ExtraBudgetCents > 0 {
		b, err := sendbacksql.New(tx).RaiseEstimate(ctx, sendbacksql.RaiseEstimateParams{RequestID: req.ID, ExtraCents: in.ExtraBudgetCents})
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
		if err == nil {
			before = &b
		}
	}
	variation.EstimateBefore = before
	target := ""
	if t, err := engine.LoadType(ctx, tx, RequestType); err != nil {
		if !errors.Is(err, engine.ErrNotFound) {
			return nil, err
		}
	} else if st, ok := engine.StateByMeaning(t.States, engine.MeaningApproval); ok {
		target = st.Name
	}
	if target == "" {
		return nil, engine.InvalidCode("validation.sendback.approval_phase_missing", "phase", "il processo della richiesta non ha la fase «Approvazione»")
	}
	comment := fmt.Sprintf("Variazione chiesta dal business: +%d giorni, +%.2f € di budget. %s", in.ExtraDays, float64(in.ExtraBudgetCents)/100, in.Note)
	if err := s.move(ctx, tx, a, req, target, strings.TrimSpace(comment)); err != nil {
		return nil, err
	}
	return variation, nil
}

// decideClose: il business chiude il progetto, senza restituire budget.
func (s *Service) decideClose(ctx context.Context, tx pgx.Tx, a engine.Actor, ret *Return, note string) (*CloseResult, error) {
	pj, err := s.eng.Get(ctx, tx, engine.SystemReader, ret.ProjectID)
	if err != nil {
		return nil, err
	}
	return s.closeProject(ctx, tx, a, pj, &ret.ID, note, false)
}

// recordDecision registra la decisione nelle attività di richiesta e progetto, nel registro e nella notifica ai seguaci.
func (s *Service) recordDecision(ctx context.Context, tx pgx.Tx, a engine.Actor, req *engine.Element, ret *Return, in DecideInput, byAdmin bool) error {
	added := decisionPayload{ReturnID: ret.ID, Decision: in.Decision, Note: in.Note, ByAdmin: byAdmin}
	if err := engine.AddActivity(ctx, tx, req.ID, a.MemberID, "project", "return_decision", added, nil); err != nil {
		return err
	}
	if err := engine.AddActivity(ctx, tx, ret.ProjectID, a.MemberID, "project", "return_decision", added, nil); err != nil {
		return err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "demand.return.decide", EntityType: RequestType, EntityID: req.ID, ActorAccountID: a.AccountID,
		ActorMemberID: a.MemberID, IP: a.IP}, added); err != nil {
		return err
	}
	cat := "in_progress"
	if in.Decision == DecisionClose {
		cat = "cancelled"
	}
	return s.notifyProject(ctx, tx, a, ret.ProjectID, "Decisione del business", map[string]string{DecisionProceed: "Prosegue", DecisionVariation: "Chiede una variazione", DecisionClose: "Chiude"}[in.Decision], cat)
}

// ---------------------------------------------------------------------
// Chiudi e restituisci

// ClosePreview: cosa succede chiudendo il progetto e quanto budget torna a chi.
type ClosePreview struct {
	ProjectOpen bool                   `json:"project_open"`
	Requests    []RequestRef           `json:"requests"`
	Waiting     bool                   `json:"waiting"` // c'è un ritorno aperto: decide il business
	ByAdmin     bool                   `json:"by_admin"`
	Budget      *finance.ReturnPreview `json:"budget"`
}

func (s *Service) closeIDs(pj *engine.Element, reqs []*engine.Element) []string {
	ids := []string{pj.ID}
	for _, r := range reqs {
		ids = append(ids, r.ID)
	}
	return ids
}

func (s *Service) ClosePreview(ctx context.Context, tx pgx.Tx, a engine.Actor, ref string) (*ClosePreview, error) {
	pj, err := s.project(ctx, tx, a, ref)
	if err != nil {
		return nil, err
	}
	ok, err := s.canClose(ctx, tx, a, pj.ID)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, engine.ErrForbidden
	}
	reqs, err := s.requestsOf(ctx, tx, pj.ID)
	if err != nil {
		return nil, err
	}
	out := &ClosePreview{ProjectOpen: open(pj), Requests: []RequestRef{}}
	for _, r := range reqs {
		out.Requests = append(out.Requests, RequestRef{ID: r.ID, Key: r.Key, Title: r.Title, Phase: r.State, Open: open(r)})
	}
	if out.Waiting, err = sendbacksql.New(tx).OpenReturnOfProjectExists(ctx, pj.ID); err != nil {
		return nil, err
	}
	out.ByAdmin = engine.ActsAsAdmin(a)
	out.Budget, err = s.fin.ElementReturnPreview(ctx, tx, s.closeIDs(pj, reqs))
	return out, err
}

// CloseInput: la motivazione della chiusura.
type CloseInput struct {
	Reason string `json:"reason"`
}

// CloseResult: cosa è stato chiuso.
type CloseResult struct {
	ProjectPhase string                `json:"project_phase"`
	Requests     []RequestRef          `json:"requests"`
	Budget       *finance.ReturnResult `json:"budget,omitempty"`
}

// Close: il progetto si annulla, la richiesta si chiude e il budget non impegnato torna al padre.
func (s *Service) Close(ctx context.Context, tx pgx.Tx, a engine.Actor, ref string, in CloseInput) (*CloseResult, error) {
	pj, err := s.project(ctx, tx, a, ref)
	if err != nil {
		return nil, err
	}
	ok, err := s.canClose(ctx, tx, a, pj.ID)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, engine.ErrForbidden
	}
	in.Reason = strings.TrimSpace(in.Reason)
	if in.Reason == "" {
		return nil, engine.Required("reason", "scrivi perché si chiude il progetto")
	}
	if len([]rune(in.Reason)) > maxText {
		return nil, engine.TooLong("reason", maxText, "testo troppo lungo (massimo %d caratteri)", maxText)
	}
	// Con un ritorno aperto decide il business; chi amministra può chiuderlo d'ufficio, con la motivazione.
	var retID *string
	if id, err := sendbacksql.New(tx).OpenReturnOfProject(ctx, pj.ID); err == nil {
		retID = &id
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	if retID != nil && !engine.ActsAsAdmin(a) {
		return nil, engine.InvalidCode("validation.sendback.decision_pending", "project", "la richiesta aspetta la decisione del business: la chiusura la decide lui dal portale")
	}
	res, err := s.closeProject(ctx, tx, a, pj, retID, in.Reason, true)
	if err != nil {
		return nil, err
	}
	if retID != nil {
		if err := sendbacksql.New(tx).CloseReturnByAdmin(ctx, sendbacksql.CloseReturnByAdminParams{ID: *retID, DecidedBy: sqlval.OptionalString(a.MemberID), Note: "D'ufficio: " + in.Reason}); err != nil {
			return nil, err
		}
	}
	return res, nil
}

// closeRequest porta una richiesta aperta del progetto chiuso in una fase di annullamento o di fine, se il processo lo permette.
func (s *Service) closeRequest(ctx context.Context, tx pgx.Tx, a engine.Actor, r *engine.Element, reason string) (RequestRef, error) {
	ref := RequestRef{ID: r.ID, Key: r.Key, Title: r.Title, Phase: r.State, Open: open(r)}
	if !ref.Open {
		return ref, nil
	}
	rp, _, err := s.eng.Phases(ctx, tx, r)
	if err != nil {
		return ref, err
	}
	var cands []string
	for _, cat := range []string{"cancelled", "done"} {
		for _, st := range rp {
			if st.Category == cat && !strings.EqualFold(st.Name, r.State) {
				cands = append(cands, st.Name)
				break
			}
		}
	}
	for _, to := range cands {
		if err := s.move(ctx, tx, a, r, to, "Il progetto è stato chiuso: "+reason); err == nil {
			ref.Phase, ref.Open = to, false
			break
		}
	}
	return ref, nil
}

// closeProject è il cuore comune della chiusura (azione diretta e decisione «chiudi»).
func (s *Service) closeProject(ctx context.Context, tx pgx.Tx, a engine.Actor, pj *engine.Element, returnID *string, reason string, withBudget bool) (*CloseResult, error) {
	if !open(pj) {
		return nil, engine.InvalidCode("validation.sendback.project_closed", "project", "il progetto è già chiuso o annullato")
	}
	phases, _, err := s.eng.Phases(ctx, tx, pj)
	if err != nil {
		return nil, err
	}
	target := ""
	for _, st := range phases {
		if st.Category == "cancelled" {
			target = st.Name
			break
		}
	}
	if target == "" {
		return nil, engine.InvalidCode("validation.sendback.project_cannot_cancel", "project", "il processo del progetto non ha una fase di annullamento")
	}
	if err := s.move(ctx, tx, a, pj, target, "Chiuso senza completare: "+reason); err != nil {
		return nil, err
	}
	res := &CloseResult{ProjectPhase: target, Requests: []RequestRef{}}
	reqs, err := s.requestsOf(ctx, tx, pj.ID)
	if err != nil {
		return nil, err
	}
	for _, r := range reqs {
		ref, err := s.closeRequest(ctx, tx, a, r, reason)
		if err != nil {
			return nil, err
		}
		res.Requests = append(res.Requests, ref)
	}
	ids := s.closeIDs(pj, reqs)
	br, err := s.fin.ReturnUnused(ctx, tx, a, ids, reason)
	if err != nil {
		return nil, err
	}
	if err := s.fin.SaveProjectReturn(ctx, tx, a, pj.ID, returnID, br, reason); err != nil {
		return nil, err
	}
	if withBudget {
		res.Budget = br
	}
	if err := engine.AddActivity(ctx, tx, pj.ID, a.MemberID, "project", "closed_unfinished", closedActivity{Reason: reason, ReturnedCents: br.TotalCents}, nil); err != nil {
		return nil, err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "project.close_return", EntityType: projects.TypeProject, EntityID: pj.ID, ActorAccountID: a.AccountID,
		ActorMemberID: a.MemberID, IP: a.IP}, closeAudit{Reason: reason, ReturnCents: br.TotalCents, BatchID: br.BatchID}); err != nil {
		return nil, err
	}
	return res, nil
}
