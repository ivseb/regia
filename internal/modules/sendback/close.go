package sendback

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/finance"
	"regia/internal/modules/projects"
	"regia/internal/modules/sendback/internal/sendbacksql"
	"regia/internal/platform/audit"
	"regia/internal/platform/sqlval"
)

// ---------------------------------------------------------------------
// Chiudi e restituisci

// ClosePreview: cosa succede chiudendo il progetto e quanto budget torna a chi.
type ClosePreview struct {
	ProjectOpen bool         `json:"project_open"`
	Requests    []RequestRef `json:"requests"`
	Waiting     bool         `json:"waiting"` // c'è un ritorno aperto: decide il business
	ByAdmin     bool         `json:"by_admin"`
	// Close: se la chiusura la fa chi guarda o la decide il business.
	Close  CloseMode              `json:"close"`
	Budget *finance.ReturnPreview `json:"budget"`
}

// closeIDs: di chi si restituisce il budget. Quello della richiesta torna solo con il progetto che lo porta.
func (s *Service) closeIDs(pj *engine.Element, reqs []projectRequest) []string {
	ids := []string{pj.ID}
	for _, r := range reqs {
		if r.carries {
			ids = append(ids, r.ID)
		}
	}
	return ids
}

// ClosePreview mostra che cosa succede chiudendo il progetto: richieste coinvolte, se c'è un ritorno aperto
// che aspetta il business e quanto budget non impegnato tornerebbe. Non scrive nulla; ErrForbidden a chi non
// può chiudere il progetto.
func (s *Service) ClosePreview(ctx context.Context, tx pgx.Tx, a engine.Actor, ref string) (*ClosePreview, error) {
	pj, err := s.project(ctx, tx, a, ref)
	if err != nil {
		return nil, err
	}
	reqs, err := s.requestsOf(ctx, tx, pj.ID)
	if err != nil {
		return nil, err
	}
	if ok, err := s.canFree(ctx, tx, a, pj, reqs); err != nil {
		return nil, err
	} else if !ok {
		return nil, engine.ErrForbidden
	}
	out := &ClosePreview{ProjectOpen: open(pj), Requests: []RequestRef{}}
	if out.Close, err = s.closeMode(ctx, tx, a, reqs); err != nil {
		return nil, err
	}
	for _, r := range reqs {
		out.Requests = append(out.Requests, r.ref())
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

// Close: il progetto si annulla, la richiesta si chiude (se non ha altri progetti in lavorazione) e il budget non impegnato torna al padre.
func (s *Service) Close(ctx context.Context, tx pgx.Tx, a engine.Actor, ref string, in CloseInput) (*CloseResult, error) {
	pj, err := s.project(ctx, tx, a, ref)
	if err != nil {
		return nil, err
	}
	reqs, err := s.requestsOf(ctx, tx, pj.ID)
	if err != nil {
		return nil, err
	}
	if ok, err := s.canFree(ctx, tx, a, pj, reqs); err != nil {
		return nil, err
	} else if !ok {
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
	if retID == nil {
		if m, err := s.closeMode(ctx, tx, a, reqs); err != nil {
			return nil, err
		} else if m.Mode == ClosePropose {
			return nil, engine.InvalidCode("validation.sendback.business_closes", "project", "la chiusura di questo progetto la decide il business: proponila, e deciderà dal portale")
		}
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

// resumeRequest: la richiesta che va avanti con altri progetti non resta ad aspettare una decisione già presa su
// questo: se era tornata indietro per lui, riprende dalla fase di prima.
func (s *Service) resumeRequest(ctx context.Context, tx pgx.Tx, a engine.Actor, r projectRequest, returnID *string, reason string) (RequestRef, error) {
	ref := r.ref()
	if returnID == nil {
		return ref, nil
	}
	rets, err := s.returnByID(ctx, tx, *returnID)
	if err != nil {
		return ref, err
	}
	if len(rets) == 0 || rets[0].RequestID != r.ID || !strings.EqualFold(r.State, rets[0].ToPhase) {
		return ref, nil
	}
	if err := s.move(ctx, tx, a, r.Element, rets[0].FromPhase, "La richiesta prosegue con gli altri progetti: "+reason); err != nil {
		return ref, err
	}
	ref.Phase = rets[0].FromPhase
	return ref, nil
}

// closeRequest porta una richiesta aperta del progetto chiuso in una fase di annullamento o di fine, se il processo lo permette.
func (s *Service) closeRequest(ctx context.Context, tx pgx.Tx, a engine.Actor, r projectRequest, returnID *string, reason string) (RequestRef, error) {
	ref := r.ref()
	if !ref.Open {
		return ref, nil
	}
	if ref.StaysOpen {
		return s.resumeRequest(ctx, tx, a, r, returnID, reason)
	}
	rp, _, err := s.eng.Phases(ctx, tx, r.Element)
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
		if err := s.move(ctx, tx, a, r.Element, to, "Il progetto è stato chiuso: "+reason); err == nil {
			ref.Phase, ref.Open = to, false
			break
		}
	}
	return ref, nil
}

// closeProject è il cuore comune della chiusura (azione diretta e decisione «chiudi»).
func (s *Service) closeProject(ctx context.Context, tx pgx.Tx, a engine.Actor, pj *engine.Element, returnID *string, reason string, withBudget bool) (*CloseResult, error) {
	ctx = s.fin.Closing(ctx)
	reqs, err := s.requestsOf(ctx, tx, pj.ID)
	if err != nil {
		return nil, err
	}
	target, err := s.cancelProject(ctx, tx, a, pj, reqs, reason)
	if err != nil {
		return nil, err
	}
	// L'annullo del progetto può aver già spostato le sue richieste.
	if reqs, err = s.requestsOf(ctx, tx, pj.ID); err != nil {
		return nil, err
	}
	res := &CloseResult{ProjectPhase: target, Requests: []RequestRef{}}
	for _, r := range reqs {
		ref, err := s.closeRequest(ctx, tx, a, r, returnID, reason)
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

// cancelProject annulla il progetto e dice in che fase è. Uno già annullato resta dov'è, se la sua richiesta tiene ancora fermi
// i soldi: la chiusura serve a liberarli.
func (s *Service) cancelProject(ctx context.Context, tx pgx.Tx, a engine.Actor, pj *engine.Element, reqs []projectRequest, reason string) (string, error) {
	if !open(pj) {
		if !leftBehind(pj, reqs) {
			return "", errProjectClosed()
		}
		return pj.State, nil
	}
	phases, _, err := s.eng.Phases(ctx, tx, pj)
	if err != nil {
		return "", err
	}
	i := slices.IndexFunc(phases, func(st engine.State) bool { return st.Category == "cancelled" })
	if i < 0 {
		return "", engine.InvalidCode("validation.sendback.project_cannot_cancel", "project", "il processo del progetto non ha una fase di annullamento")
	}
	return phases[i].Name, s.move(ctx, tx, a, pj, phases[i].Name, "Chiuso senza completare: "+reason)
}
