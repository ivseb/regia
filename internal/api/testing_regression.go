package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/ai"
	"regia/internal/engine"
	"regia/internal/modules/devsecops"
	"regia/internal/modules/testmgmt"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
)

// Regressione per rischio di un ciclo di test (docs/development/test-management.md). Le rotte stanno
// sotto /api/v1/testing: con il modulo spento rispondono «module.disabled». Il calcolo mette
// insieme tre moduli con i permessi della persona: cosa è cambiato (DevSecOps: commit e file
// nella finestra della versione), chi dipende dall'applicazione (architettura) e i casi
// (gestione dei test). L'AI, se la funzione «regression» è pronta, ordina e spiega.

// Profondità delle dipendenti nel grafo.
const regressionDepth = 3

func (s *Server) testingRegressionRoutes(mux *http.ServeMux) {
	const base = "/api/v1/testing/cycles/{id}/regression"
	mux.HandleFunc("GET "+base, inTenant(s.tmRegressionOpen))
	mux.HandleFunc("POST "+base, inTenant(s.tmRegressionPropose))
	mux.HandleFunc("POST "+base+"/decide", inTenant(s.tmRegressionDecide))
}

// regressionView è la risposta: le proposte aperte e, dopo il calcolo, su cosa si basano.
type regressionView struct {
	Proposals  []testmgmt.RegressionProposal `json:"proposals"`
	AIReady    bool                          `json:"ai_ready"`
	AI         bool                          `json:"ai"`
	AIError    string                        `json:"ai_error,omitempty"`
	Services   []devsecops.ServiceChanges    `json:"services,omitempty"`
	Changed    *int                          `json:"changed,omitempty"`    // elementi cambiati
	Files      *int                          `json:"files,omitempty"`      // file cambiati
	Dependents *int                          `json:"dependents,omitempty"` // applicazioni dipendenti
}

func (s *Server) tmRegressionOpen(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*regressionView, error) {
		props, err := s.tm.OpenRegression(r.Context(), tx, actorOf(r, p), r.PathValue("id"))
		if err != nil {
			return nil, err
		}
		v := &regressionView{Proposals: props, AIReady: s.ai != nil && s.ai.RegressionReady(r.Context(), tx)}
		for _, x := range props {
			v.AI = v.AI || x.AI
		}
		return v, nil
	})
}

// regressionCycle legge il ciclo e controlla che si possa proporre la regressione.
func (s *Server) regressionCycle(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) (*testmgmt.CycleView, error) {
	if !actor.Has(testmgmt.PermWrite) {
		return nil, engine.ErrForbidden
	}
	cv, err := s.tm.Cycle(ctx, tx, actor, id)
	if err != nil {
		return nil, err
	}
	if cv.Origin != "native" {
		return nil, engine.InvalidCode("validation.testing.imported", "cycle", "il ciclo viene da ALM e si legge soltanto")
	}
	if cv.Application == nil {
		return nil, engine.InvalidCode("validation.testing.regression_application", "application", "indica l'applicazione del ciclo: serve per sapere cosa è cambiato")
	}
	return cv, nil
}

func (s *Server) tmRegressionPropose(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	ctx := r.Context()
	actor := actorOf(r, p)
	id := r.PathValue("id")
	var (
		cv      *testmgmt.CycleView
		changes *devsecops.AppChanges
		cands   []testmgmt.RegressionCandidate
		deps    []testmgmt.DependentApp
		aiReady bool
	)
	err := s.db.InTenant(ctx, p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		var err error
		if cv, err = s.regressionCycle(ctx, tx, actor, id); err != nil {
			return err
		}
		changes = &devsecops.AppChanges{Services: []devsecops.ServiceChanges{}, Files: map[string]int{}}
		if s.dso != nil {
			if changes, err = s.dso.ChangesOf(ctx, tx, cv.Application.ID, cv.Version, time.Now()); err != nil {
				return err
			}
		}
		if s.arch != nil {
			// Le dipendenti si leggono con i permessi della persona: senza la lettura dell'architettura
			// il segnale manca, il resto no.
			imp, ierr := s.arch.Impact(ctx, tx, actor, cv.Application.ID, "dependents", regressionDepth)
			if ierr == nil {
				for _, it := range imp.Items {
					deps = append(deps, testmgmt.DependentApp{ID: it.ID, Key: it.Key, Name: it.Name, Via: it.Via, Level: it.Level})
				}
			} else if !errors.Is(ierr, engine.ErrForbidden) && !isValidation(ierr) && !errors.Is(ierr, engine.ErrNotFound) {
				return ierr
			}
		}
		if cands, err = s.tm.RegressionCandidates(ctx, tx, actor, cv, testmgmt.RegressionInput{Changed: changes.Elements, Files: changes.Files, Dependents: deps}); err != nil {
			return err
		}
		aiReady = s.ai != nil && s.ai.RegressionReady(ctx, tx)
		return nil
	})
	if err != nil {
		s.engineError(w, r, err)
		return
	}
	out := &regressionView{AIReady: aiReady, Services: changes.Services}
	nc, nf, nd := len(changes.Elements), len(changes.Files), len(deps)
	out.Changed, out.Files, out.Dependents = &nc, &nf, &nd

	// L'AI ordina e spiega; un suo errore non toglie la proposta.
	why := map[string]string{}
	if aiReady && len(cands) > 0 {
		items := make([]ai.RegressionItem, 0, len(cands))
		for _, c := range cands {
			it := ai.RegressionItem{CaseID: c.CaseID, CaseKey: c.CaseKey, Title: c.Title, Score: c.Score}
			for _, rr := range c.Reasons {
				it.Reasons = append(it.Reasons, rr.Describe())
			}
			items = append(items, it)
		}
		order, aerr := s.ai.Regression(ctx, p.TenantID, actor, s.memberLang(r, p), regressionCycleText(cv, changes, deps), items)
		if aerr != nil {
			s.log.Warn("regressione: ordine dell'AI non disponibile", "errore", aerr, "request_id", requestID(ctx))
			out.AIError = aiErrorCode(aerr)
		} else {
			out.AI = true
			cands = reorder(cands, order.Keys)
			for _, c := range cands {
				why[c.CaseID] = order.Why[c.CaseKey]
			}
		}
	}
	err = s.db.InTenant(ctx, p.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		var err error
		out.Proposals, err = s.tm.SaveRegression(ctx, tx, actor, cv.ID, cands, out.AI, why)
		return err
	})
	if err != nil {
		s.engineError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// reorder mette prima i candidati nell'ordine dell'AI, poi gli altri nell'ordine del punteggio.
func reorder(cands []testmgmt.RegressionCandidate, keys []string) []testmgmt.RegressionCandidate {
	byKey := map[string]int{}
	for i, c := range cands {
		byKey[c.CaseKey] = i
	}
	used := map[int]bool{}
	out := make([]testmgmt.RegressionCandidate, 0, len(cands))
	for _, k := range keys {
		if i, ok := byKey[k]; ok && !used[i] {
			used[i] = true
			out = append(out, cands[i])
		}
	}
	for i, c := range cands {
		if !used[i] {
			out = append(out, c)
		}
	}
	return out
}

// regressionCycleText descrive il ciclo e i cambiamenti per il modello.
func regressionCycleText(cv *testmgmt.CycleView, ch *devsecops.AppChanges, deps []testmgmt.DependentApp) string {
	var b strings.Builder
	fmt.Fprintf(&b, "ciclo: «%s» · applicazione %s «%s» · versione %s · ambiente %s\n", cv.Name, cv.Application.Key, cv.Application.Title, orDash(cv.Version), orDash(cv.Environment))
	for _, sc := range ch.Services {
		basis := "lavoro non ancora in produzione"
		if sc.Basis == devsecops.ChangesRelease {
			basis = "finestra del rilascio con questa versione"
		}
		fmt.Fprintf(&b, "servizio %s: %d commit (%s)\n", sc.Service, sc.Commits, basis)
	}
	fmt.Fprintf(&b, "elementi cambiati: %d · file cambiati: %d · applicazioni dipendenti: %d\n", len(ch.Elements), len(ch.Files), len(deps))
	return b.String()
}

func orDash(s string) string {
	if strings.TrimSpace(s) == "" {
		return "—"
	}
	return s
}

func isValidation(err error) bool {
	var ve *engine.ValidationError
	return errors.As(err, &ve)
}

// aiErrorCode è il codice dell'errore dell'AI, per dirlo nella pagina.
func aiErrorCode(err error) string {
	var ae *ai.Error
	if errors.As(err, &ae) && ae.Code != "" {
		return ae.Code
	}
	return "ai.provider_error"
}

func (s *Server) tmRegressionDecide(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Accept   []string `json:"accept"`
		Discard  []string `json:"discard"`
		Assignee string   `json:"assignee"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	ctx := r.Context()
	actor := actorOf(r, p)
	id := r.PathValue("id")
	if !actor.Has(testmgmt.PermWrite) {
		s.engineError(w, r, engine.ErrForbidden)
		return
	}
	if len(in.Accept) == 0 && len(in.Discard) == 0 {
		s.engineError(w, r, engine.InvalidCode("validation.testing.ai_nothing", "accept", "scegli almeno una proposta da aggiungere o da scartare"))
		return
	}
	var open []testmgmt.RegressionProposal
	if err := s.db.InTenant(ctx, p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		var err error
		open, err = s.tm.OpenRegression(ctx, tx, actor, id)
		return err
	}); err != nil {
		s.engineError(w, r, err)
		return
	}
	byID := map[string]testmgmt.RegressionProposal{}
	for _, x := range open {
		byID[x.ID] = x
	}
	type failed struct {
		ID      string `json:"id"`
		CaseKey string `json:"case_key"`
		Error   string `json:"error"`
	}
	out := struct {
		Added     []string                      `json:"added"`
		Failed    []failed                      `json:"failed"`
		Discarded int                           `json:"discarded"`
		Proposals []testmgmt.RegressionProposal `json:"proposals"`
	}{Added: []string{}, Failed: []failed{}, Proposals: []testmgmt.RegressionProposal{}}
	var decided []testmgmt.RegressionDecision
	var aiStatus, aiCases []string
	done := map[string]bool{}
	note := func(x testmgmt.RegressionProposal, d testmgmt.RegressionDecision) {
		decided = append(decided, d)
		if x.AI {
			aiStatus, aiCases = append(aiStatus, d.Status), append(aiCases, x.CaseID)
		}
	}
	for _, pid := range in.Accept {
		x, ok := byID[pid]
		if !ok || done[pid] {
			continue // già decisa, di un'altra persona o inesistente
		}
		done[pid] = true
		// Un caso alla volta: un caso diventato obsoleto non ferma gli altri.
		err := s.db.InTenant(ctx, p.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
			_, err := s.tm.AddItems(langCtx(ctx, tx, p), tx, actor, id, testmgmt.PlanInput{Cases: []string{x.CaseID}, Assignee: in.Assignee})
			return err
		})
		if err != nil {
			msg, ok := caseErrorText(err)
			if !ok {
				s.log.Warn("regressione: caso non aggiunto al ciclo", "errore", err, "request_id", requestID(ctx))
			}
			out.Failed = append(out.Failed, failed{ID: pid, CaseKey: x.CaseKey, Error: msg})
			note(x, testmgmt.RegressionDecision{ID: pid, Status: "failed", Error: msg})
			continue
		}
		out.Added = append(out.Added, x.CaseKey)
		note(x, testmgmt.RegressionDecision{ID: pid, Status: "accepted"})
	}
	for _, pid := range in.Discard {
		x, ok := byID[pid]
		if !ok || done[pid] {
			continue
		}
		done[pid] = true
		out.Discarded++
		note(x, testmgmt.RegressionDecision{ID: pid, Status: "discarded"})
	}
	if err := s.db.InTenant(ctx, p.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		return s.tm.DecideRegression(ctx, tx, actor, decided)
	}); err != nil {
		s.engineError(w, r, err)
		return
	}
	if s.ai != nil && len(aiStatus) > 0 {
		s.ai.RegressionDecided(ctx, p.TenantID, actor, aiStatus, aiCases)
	}
	for _, x := range open {
		if !done[x.ID] {
			out.Proposals = append(out.Proposals, x)
		}
	}
	writeJSON(w, http.StatusOK, out)
}
