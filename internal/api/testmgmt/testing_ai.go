package testmgmt

import (
	"errors"
	"net/http"
	"slices"
	"strings"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/ai"
	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/modules/testmgmt"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
)

func (s *Server) testingAIRoutes(mux *http.ServeMux) {
	const base = "/api/v1/testing/ai/proposals"
	mux.HandleFunc("GET "+base, shared.InTenant(s.tmAIOpen))
	mux.HandleFunc("POST "+base, shared.InTenant(s.tmAIPropose))
	mux.HandleFunc("POST "+base+"/decide", shared.InTenant(s.tmAIDecide))
}

// tmAIOpen: le proposte ancora aperte della persona per la story (?element=KEY).
func (s *Server) tmAIOpen(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	s.AiTx(w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.Assistant.OpenTestCases(r.Context(), tx, shared.ActorOf(r, p), r.URL.Query().Get("element"))
	})
}

// tmAIPropose chiede al modello i casi di test della story {"element"}.
func (s *Server) tmAIPropose(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Element string `json:"element"`
	}
	actor := shared.ActorOf(r, p)
	if !actor.Has(testmgmt.PermWrite) {
		s.EngineError(w, r, engine.ErrForbidden)
		return
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	res, err := s.Assistant.TestCases(r.Context(), p.TenantID, actor, s.MemberLang(r, p), in.Element)
	if err != nil {
		s.AiError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, res)
}

type tmAIAccept struct {
	ID            string           `json:"id"`
	Title         *string          `json:"title"`
	Preconditions *string          `json:"preconditions"`
	Steps         *[]testmgmt.Step `json:"steps"`
}

type tmAIDecideInput struct {
	Element  string       `json:"element"`
	Space    string       `json:"space"`
	FolderID string       `json:"folder_id"`
	Accept   []tmAIAccept `json:"accept"`
	Discard  []string     `json:"discard"`
}

type tmAICreated struct {
	ID      string `json:"id"`
	CaseID  string `json:"case_id"`
	CaseKey string `json:"case_key"`
	Title   string `json:"title"`
	Edited  bool   `json:"edited"`
}

type tmAIFailed struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Error string `json:"error"`
}

// tmAIDecide crea i casi accettati (anche cambiati) nello spazio della story o in quello indicato,
// con i passi e la relazione «verifica» verso la story, e scarta gli altri indicati.
func (s *Server) tmAIDecide(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in tmAIDecideInput
	actor := shared.ActorOf(r, p)
	if !actor.Has(testmgmt.PermWrite) {
		s.EngineError(w, r, engine.ErrForbidden)
		return
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	if len(in.Accept) == 0 && len(in.Discard) == 0 {
		s.EngineError(w, r, engine.InvalidCode("validation.testing.ai_nothing", "accept", "scegli almeno una proposta da creare o da scartare"))
		return
	}
	var open *ai.TestCasesResult
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		var err error
		open, err = s.Assistant.OpenTestCases(r.Context(), tx, actor, in.Element)
		return err
	})
	if err != nil {
		s.AiError(w, r, err)
		return
	}
	byID := map[string]ai.TestCaseProposal{}
	for _, x := range open.Proposals {
		byID[x.ID] = x
	}
	space := strings.TrimSpace(in.Space)
	if space == "" {
		space = open.SpaceKey
	}
	out := tmAIDecideOut{Created: []tmAICreated{}, Failed: []tmAIFailed{}}
	var decided []ai.TestCaseDecision
	done := map[string]bool{}
	for _, a := range in.Accept {
		prop, ok := byID[a.ID]
		if !ok || done[a.ID] {
			continue // già decisa, di un'altra persona o inesistente
		}
		done[a.ID] = true
		decided = append(decided, s.acceptAIProposal(r, p, actor, in, a, prop, open, space, &out))
	}
	for _, id := range in.Discard {
		if _, ok := byID[id]; !ok || done[id] {
			continue
		}
		done[id] = true
		decided = append(decided, ai.TestCaseDecision{ID: id, StoryID: open.StoryID, Status: "discarded"})
		out.Discarded++
	}
	if err := s.Assistant.TestCasesDecided(r.Context(), p.TenantID, actor, decided); err != nil {
		s.AiError(w, r, err)
		return
	}
	out.Proposals = []ai.TestCaseProposal{}
	for _, x := range open.Proposals {
		if !done[x.ID] {
			out.Proposals = append(out.Proposals, x)
		}
	}
	shared.WriteJSON(w, http.StatusOK, out)
}

// tmAIDecideOut è la risposta della decisione sulle proposte dell'AI.
type tmAIDecideOut struct {
	Created   []tmAICreated         `json:"created"`
	Failed    []tmAIFailed          `json:"failed"`
	Discarded int                   `json:"discarded"`
	Proposals []ai.TestCaseProposal `json:"proposals"`
}

// aiCaseInput costruisce il caso da creare dalla proposta e dalle modifiche di chi decide; dice anche se è stato cambiato.
func aiCaseInput(a tmAIAccept, prop ai.TestCaseProposal, open *ai.TestCasesResult, in tmAIDecideInput, space string) (testmgmt.CaseInput, bool) {
	ci := testmgmt.CaseInput{Space: space, FolderID: in.FolderID, Title: prop.Title, Preconditions: prop.Preconditions, Verifies: []string{open.Story}}
	for _, st := range prop.Steps {
		ci.Steps = append(ci.Steps, testmgmt.Step{Action: st.Action, Expected: st.Expected, Data: st.Data})
	}
	orig := ci
	if a.Title != nil {
		ci.Title = strings.TrimSpace(*a.Title)
	}
	if a.Preconditions != nil {
		ci.Preconditions = strings.TrimSpace(*a.Preconditions)
	}
	if a.Steps != nil {
		// I passi lasciati vuoti nell'elenco modificato non contano.
		ci.Steps = nil
		for _, st := range *a.Steps {
			st = testmgmt.Step{Action: strings.TrimSpace(st.Action), Expected: strings.TrimSpace(st.Expected), Data: strings.TrimSpace(st.Data)}
			if st != (testmgmt.Step{}) {
				ci.Steps = append(ci.Steps, st)
			}
		}
	}
	return ci, ci.Title != orig.Title || ci.Preconditions != orig.Preconditions || !slices.Equal(ci.Steps, orig.Steps)
}

// acceptAIProposal crea il caso di una proposta accettata e aggiorna creati o falliti della risposta.
func (s *Server) acceptAIProposal(r *http.Request, p *auth.Principal, actor engine.Actor, in tmAIDecideInput, a tmAIAccept, prop ai.TestCaseProposal, open *ai.TestCasesResult, space string, out *tmAIDecideOut) ai.TestCaseDecision {
	ci, edited := aiCaseInput(a, prop, open, in, space)
	var cv *testmgmt.CaseView
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		if strings.TrimSpace(ci.Title) == "" {
			return engine.InvalidCode("validation.testing.ai_title", "title", "il titolo del caso è vuoto")
		}
		var err error
		cv, err = s.TestManagement.CreateCase(shared.LangCtx(r.Context(), tx, p), tx, actor, ci)
		return err
	})
	d := ai.TestCaseDecision{ID: a.ID, StoryID: open.StoryID, Status: "accepted"}
	if edited {
		d.Status = "edited"
	}
	if err != nil {
		msg, ok := caseErrorText(err)
		if !ok {
			s.Log.Warn("caso di test dalla proposta dell'AI", "error", err, "request_id", shared.RequestID(r.Context()))
		}
		d.Status, d.Error = "failed", msg
		out.Failed = append(out.Failed, tmAIFailed{ID: a.ID, Title: ci.Title, Error: msg})
	} else {
		d.CaseID = cv.ID
		out.Created = append(out.Created, tmAICreated{ID: a.ID, CaseID: cv.ID, CaseKey: cv.Key, Title: cv.Title, Edited: edited})
	}
	return d
}

// caseErrorText è il motivo leggibile per cui un caso non si è creato (false = errore interno).
func caseErrorText(err error) (string, bool) {
	var ve *engine.ValidationError
	switch {
	case errors.As(err, &ve):
		return ve.Msg, true
	case errors.Is(err, engine.ErrForbidden):
		return "non puoi creare casi di test in questo spazio", true
	case errors.Is(err, engine.ErrNotFound):
		return "spazio o cartella inesistente", true
	}
	return "errore interno: riprova", false
}
