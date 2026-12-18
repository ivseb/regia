package api

import (
	"errors"
	"math"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/ai"
	"regia/internal/engine"
	"regia/internal/modules/work"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
)

// Story proposte dall'AI per un epic (funzione «stories»). Le rotte stanno sotto
// /api/v1/work/elements/{ref}: con il modulo «work» spento rispondono «module.disabled» come le
// altre. Serve il permesso di lavorare negli spazi dei team (quello con cui si creano le story,
// work.CreateItem) e di leggere l'epic. La proposta la fa il livello AI; la creazione passa dal
// lavoro dei team con i permessi della persona e gli esiti tornano al livello AI per la resa.

func (s *Server) storiesAIRoutes(mux *http.ServeMux) {
	const base = "/api/v1/work/elements/{ref}/ai-stories"
	mux.HandleFunc("GET "+base, inTenant(s.stAIOpen))
	mux.HandleFunc("POST "+base, inTenant(s.stAIPropose))
	mux.HandleFunc("POST "+base+"/decide", inTenant(s.stAIDecide))
}

// stAIGate: chi non crea elementi di lavoro non chiede né decide proposte di story.
func (s *Server) stAIGate(w http.ResponseWriter, r *http.Request, p *auth.Principal) bool {
	if !actorOf(r, p).Has("element.write") {
		s.engineError(w, r, engine.ErrForbidden)
		return false
	}
	return true
}

// stAIOpen: le proposte ancora aperte della persona per l'epic.
func (s *Server) stAIOpen(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	if !s.stAIGate(w, r, p) {
		return
	}
	s.aiTx(w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.ai.OpenStories(r.Context(), tx, actorOf(r, p), r.PathValue("ref"))
	})
}

// stAIPropose chiede al modello le story dell'epic.
func (s *Server) stAIPropose(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	if !s.stAIGate(w, r, p) {
		return
	}
	res, err := s.ai.Stories(r.Context(), p.TenantID, actorOf(r, p), s.memberLang(r, p), r.PathValue("ref"))
	if err != nil {
		s.aiError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

type stAIAccept struct {
	ID          string   `json:"id"`
	Title       *string  `json:"title"`
	Description *string  `json:"description"`
	Criteria    *string  `json:"criteria"`
	Points      *float64 `json:"points"`
	// NoPoints: la persona ha tolto la stima.
	NoPoints bool `json:"no_points"`
}

type stAICreated struct {
	ID       string `json:"id"`
	StoryID  string `json:"story_id"`
	StoryKey string `json:"story_key"`
	Title    string `json:"title"`
	Edited   bool   `json:"edited"`
}

type stAIFailed struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Error string `json:"error"`
}

// stAIDecide crea le story accettate (anche cambiate) come figlie dell'epic, nello spazio
// dell'epic, con i criteri nel campo «criteri_accettazione» e la stima nei punti; scarta le altre
// indicate.
func (s *Server) stAIDecide(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Accept  []stAIAccept `json:"accept"`
		Discard []string     `json:"discard"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	if !s.stAIGate(w, r, p) {
		return
	}
	if len(in.Accept) == 0 && len(in.Discard) == 0 {
		s.engineError(w, r, engine.InvalidCode("validation.work.ai_stories_nothing", "accept", "scegli almeno una proposta da creare o da scartare"))
		return
	}
	actor := actorOf(r, p)
	var open *ai.StoriesResult
	err := s.db.InTenant(r.Context(), p.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		var err error
		open, err = s.ai.OpenStories(r.Context(), tx, actor, r.PathValue("ref"))
		return err
	})
	if err != nil {
		s.aiError(w, r, err)
		return
	}
	byID := map[string]ai.StoryProposal{}
	for _, x := range open.Proposals {
		byID[x.ID] = x
	}
	out := struct {
		Created   []stAICreated      `json:"created"`
		Failed    []stAIFailed       `json:"failed"`
		Discarded int                `json:"discarded"`
		Proposals []ai.StoryProposal `json:"proposals"`
	}{Created: []stAICreated{}, Failed: []stAIFailed{}}
	var decided []ai.StoryDecision
	done := map[string]bool{}
	for _, a := range in.Accept {
		prop, ok := byID[a.ID]
		if !ok || done[a.ID] {
			continue // già decisa, di un'altra persona o inesistente
		}
		done[a.ID] = true
		title, desc, crit, points := prop.Title, prop.Description, prop.Criteria, prop.Points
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
		edited := title != prop.Title || desc != prop.Description || crit != prop.Criteria || !samePoints(points, prop.Points)
		var st *engine.Element
		err := s.db.InTenant(r.Context(), p.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
			if title == "" {
				return engine.InvalidCode("validation.work.ai_story_title", "title", "il titolo della story è vuoto")
			}
			if crit == "" {
				return engine.InvalidCode("validation.work.ai_story_criteria", "criteria", "i criteri di accettazione sono vuoti")
			}
			if points != nil && (*points <= 0 || *points > 100) {
				return engine.InvalidCode("validation.work.ai_story_points", "points", "i punti vanno da 0 (escluso) a 100")
			}
			hasCrit, hasPoints, err := ai.StoryFieldsOf(r.Context(), tx)
			if err != nil {
				return err
			}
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
			st, err = s.work.CreateItem(langCtx(r.Context(), tx, p), tx, actor, open.SpaceKey, item)
			return err
		})
		d := ai.StoryDecision{ID: a.ID, EpicID: open.EpicID, Status: "accepted"}
		if edited {
			d.Status = "edited"
		}
		if err != nil {
			msg, ok := storyErrorText(err)
			if !ok {
				s.log.Warn("story dalla proposta dell'AI", "errore", err, "request_id", requestID(r.Context()))
			}
			d.Status, d.Error = "failed", msg
			out.Failed = append(out.Failed, stAIFailed{ID: a.ID, Title: title, Error: msg})
		} else {
			d.StoryID = st.ID
			out.Created = append(out.Created, stAICreated{ID: a.ID, StoryID: st.ID, StoryKey: st.Key, Title: st.Title, Edited: edited})
		}
		decided = append(decided, d)
	}
	for _, id := range in.Discard {
		if _, ok := byID[id]; !ok || done[id] {
			continue
		}
		done[id] = true
		decided = append(decided, ai.StoryDecision{ID: id, EpicID: open.EpicID, Status: "discarded"})
		out.Discarded++
	}
	if err := s.ai.StoriesDecided(r.Context(), p.TenantID, actor, decided); err != nil {
		s.aiError(w, r, err)
		return
	}
	out.Proposals = []ai.StoryProposal{}
	for _, x := range open.Proposals {
		if !done[x.ID] {
			out.Proposals = append(out.Proposals, x)
		}
	}
	writeJSON(w, http.StatusOK, out)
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
