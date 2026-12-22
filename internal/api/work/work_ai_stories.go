package work

import (
	"errors"
	"math"
	"net/http"
	"strings"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/ai"
	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/modules/work"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
)

// StoriesAIRoutes riserva a chi può leggere l’epic e creare elementi di lavoro le proposte di story e le relative decisioni.
func (s *Server) StoriesAIRoutes(mux *http.ServeMux) {
	const base = "/api/v1/work/elements/{ref}/ai-stories"
	mux.HandleFunc("GET "+base, shared.InTenant(s.stAIOpen))
	mux.HandleFunc("POST "+base, shared.InTenant(s.stAIPropose))
	mux.HandleFunc("POST "+base+"/decide", shared.InTenant(s.stAIDecide))
}

// stAIGate: chi non crea elementi di lavoro non chiede né decide proposte di story.
func (s *Server) stAIGate(w http.ResponseWriter, r *http.Request, p *auth.Principal) bool {
	if !shared.ActorOf(r, p).Has("element.write") {
		s.EngineError(w, r, engine.ErrForbidden)
		return false
	}
	return true
}

// stAIOpen: le proposte ancora aperte della persona per l'epic.
func (s *Server) stAIOpen(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	if !s.stAIGate(w, r, p) {
		return
	}
	s.AiTx(w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.Assistant.OpenStories(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
	})
}

// stAIPropose chiede al modello le story dell'epic.
func (s *Server) stAIPropose(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	if !s.stAIGate(w, r, p) {
		return
	}
	res, err := s.Assistant.Stories(r.Context(), p.TenantID, shared.ActorOf(r, p), s.MemberLang(r, p), r.PathValue("ref"))
	if err != nil {
		s.AiError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, res)
}

// stAIDecide crea le story accettate (anche cambiate) come figlie dell'epic, nello spazio
// dell'epic, con i criteri nel campo «criteri_accettazione» e la stima nei punti; scarta le altre
// indicate.
func (s *Server) stAIDecide(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in stAIDecideInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	if !s.stAIGate(w, r, p) {
		return
	}
	if len(in.Accept) == 0 && len(in.Discard) == 0 {
		s.EngineError(w, r, engine.InvalidCode("validation.work.ai_stories_nothing", "accept", "scegli almeno una proposta da creare o da scartare"))
		return
	}
	actor := shared.ActorOf(r, p)
	var open *ai.StoriesResult
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		var err error
		open, err = s.Assistant.OpenStories(r.Context(), tx, actor, r.PathValue("ref"))
		return err
	})
	if err != nil {
		s.AiError(w, r, err)
		return
	}
	byID := map[string]ai.StoryProposal{}
	for _, x := range open.Proposals {
		byID[x.ID] = x
	}
	out := stAIDecideResult{Created: []stAICreated{}, Failed: []stAIFailed{}}
	var decided []ai.StoryDecision
	done := map[string]bool{}
	for _, a := range in.Accept {
		prop, ok := byID[a.ID]
		if !ok || done[a.ID] {
			continue // già decisa, di un'altra persona o inesistente
		}
		done[a.ID] = true
		decided = append(decided, s.stAIAcceptOne(r, p, actor, open, prop, a, &out))
	}
	for _, id := range in.Discard {
		if _, ok := byID[id]; !ok || done[id] {
			continue
		}
		done[id] = true
		decided = append(decided, ai.StoryDecision{ID: id, EpicID: open.EpicID, Status: "discarded"})
		out.Discarded++
	}
	if err := s.Assistant.StoriesDecided(r.Context(), p.TenantID, actor, decided); err != nil {
		s.AiError(w, r, err)
		return
	}
	out.Proposals = []ai.StoryProposal{}
	for _, x := range open.Proposals {
		if !done[x.ID] {
			out.Proposals = append(out.Proposals, x)
		}
	}
	shared.WriteJSON(w, http.StatusOK, out)
}

func samePoints(a, b *float64) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

// storyErrorText è il motivo leggibile per cui una story non si è creata (false = errore interno).
func storyErrorText(err error) (string, bool) {
	var ve *engine.ValidationError
	switch {
	case errors.As(err, &ve):
		return ve.Msg, true
	case errors.Is(err, engine.ErrForbidden):
		return "non puoi creare story in questo spazio", true
	case errors.Is(err, engine.ErrNotFound):
		return "spazio o epic inesistente", true
	}
	return "errore interno: riprova", false
}

// stAIAcceptOne crea la story di una proposta accettata e accoda l'esito a out; restituisce la decisione da registrare.
func (s *Server) stAIAcceptOne(r *http.Request, p *auth.Principal, actor engine.Actor, open *ai.StoriesResult, prop ai.StoryProposal, a stAIAccept, out *stAIDecideResult) ai.StoryDecision {
	title, desc, crit, points := stAIEdited(prop, a)
	edited := title != prop.Title || desc != prop.Description || crit != prop.Criteria || !samePoints(points, prop.Points)
	var st *engine.Element
	err := s.DB.InTenant(r.Context(), p.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		var err error
		st, err = s.stAICreateStory(r, tx, p, actor, open, title, desc, crit, points)
		return err
	})
	d := ai.StoryDecision{ID: a.ID, EpicID: open.EpicID, Status: "accepted"}
	if edited {
		d.Status = "edited"
	}
	if err != nil {
		msg, ok := storyErrorText(err)
		if !ok {
			s.Log.Warn("story dalla proposta dell'AI", "error", err, "request_id", shared.RequestID(r.Context()))
		}
		d.Status, d.Error = "failed", msg
		out.Failed = append(out.Failed, stAIFailed{ID: a.ID, Title: title, Error: msg})
		return d
	}
	d.StoryID = st.ID
	out.Created = append(out.Created, stAICreated{ID: a.ID, StoryID: st.ID, StoryKey: st.Key, Title: st.Title, Edited: edited})
	return d
}

// stAIEdited applica alla proposta le modifiche della persona: ciò che non è indicato resta com'è.
func stAIEdited(prop ai.StoryProposal, a stAIAccept) (title, desc, crit string, points *float64) {
	title, desc, crit, points = prop.Title, prop.Description, prop.Criteria, prop.Points
	if a.Title != nil {
		title = strings.Join(strings.Fields(*a.Title), " ")
	}
	if a.Description != nil {
		desc = strings.TrimSpace(*a.Description)
	}
	if a.Criteria != nil {
		crit = strings.TrimSpace(*a.Criteria)
	}
	if a.NoPoints {
		points = nil
	} else if a.Points != nil {
		v := math.Round(*a.Points*10) / 10
		points = &v
	}
	return title, desc, crit, points
}

// stAICreateStory valida i campi e crea la story dentro la transazione già aperta.
func (s *Server) stAICreateStory(r *http.Request, tx pgx.Tx, p *auth.Principal, actor engine.Actor, open *ai.StoriesResult, title, desc, crit string, points *float64) (*engine.Element, error) {
	if title == "" {
		return nil, engine.InvalidCode("validation.work.ai_story_title", "title", "il titolo della story è vuoto")
	}
	if crit == "" {
		return nil, engine.InvalidCode("validation.work.ai_story_criteria", "criteria", "i criteri di accettazione sono vuoti")
	}
	if points != nil && (*points <= 0 || *points > 100) {
		return nil, engine.InvalidCode("validation.work.ai_story_points", "points", "i punti vanno da 0 (escluso) a 100")
	}
	hasCrit, hasPoints, err := ai.StoryFieldsOf(r.Context(), tx)
	if err != nil {
		return nil, err
	}
	// I campi personalizzati dell'elemento sono una mappa dinamica: le chiavi dipendono dalla configurazione del tipo.
	item := work.ItemInput{Type: work.TypeStory, Title: title, Body: desc, ParentID: open.EpicID, Fields: map[string]any{}}
	if hasCrit {
		item.Fields[work.FieldCriteria] = crit
	} else {
		// Senza il campo (archiviato o tolto dal tipo) i criteri finiscono nella descrizione.
		item.Body = strings.TrimSpace(desc + "\n\n## Criteri di accettazione\n\n" + crit)
	}
	if hasPoints && points != nil {
		item.Fields[work.FieldPoints] = *points
	}
	return s.Work.CreateItem(shared.LangCtx(r.Context(), tx, p), tx, actor, open.SpaceKey, item)
}
