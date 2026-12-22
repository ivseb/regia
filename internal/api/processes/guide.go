package processes

import (
	"net/http"
	"strconv"

	pgx "github.com/jackc/pgx/v5"

	configurationhttp "regia/internal/api/configuration"
	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/platform/auth"
)

func (s *Server) guideRoutes(mux *http.ServeMux) {
	// Le rotte dei processi non chiedono più process.admin a monte: il controllo è nel motore,
	// per processo (requireProcess), così chi è responsabile di un solo processo lo configura.
	pa := func(h func(http.ResponseWriter, *http.Request, *auth.Principal)) http.HandlerFunc {
		return shared.InTenant(h)
	}
	mux.HandleFunc("POST /api/v1/processes/{ref}/publish/preview", pa(s.previewPublish))
	mux.HandleFunc("PATCH /api/v1/processes/{ref}/versions/{number}/effective", pa(s.setInForce))
	mux.HandleFunc("GET /api/v1/processes/{ref}/guides", shared.InTenant(s.listGuides))
	mux.HandleFunc("POST /api/v1/processes/{ref}/guides", pa(s.createGuide))
	mux.HandleFunc("PATCH /api/v1/processes/{ref}/guides/{id}", pa(s.updateGuide))
	mux.HandleFunc("DELETE /api/v1/processes/{ref}/guides/{id}", pa(s.deleteGuide))
}

// previewPublish mostra che cosa farebbe la pubblicazione della bozza: da quando vale, quale versione sostituisce e, per fase, quante richieste migrano, restano o vanno spostate a mano.
// Senza una regola nel corpo propone quella predefinita.
func (s *Server) previewPublish(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var body configurationhttp.PublishBody
	if !shared.DecodeJSON(w, r, &body) {
		return
	}
	in, err := body.Input()
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*engine.PublishPreview, error) {
		return s.Engine.PreviewPublish(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in)
	})
}

// setInForce cambia le date di vigore di una versione pubblicata di un processo: l'entrata in vigore (solo per una versione programmata) e la data di fine.
// Il contenuto della versione resta immutabile; una data di fine vuota la toglie.
func (s *Server) setInForce(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	n, err := strconv.Atoi(r.PathValue("number"))
	if err != nil || n < 1 {
		shared.WriteProblem(w, r, http.StatusBadRequest, "request.invalid", "numero di versione non valido")
		return
	}
	var body inForceInput
	if !shared.DecodeJSON(w, r, &body) {
		return
	}
	var patch engine.InForcePatch
	if body.EffectiveFrom != nil {
		if patch.From, err = engine.ParseVigoreDate(*body.EffectiveFrom); err != nil {
			s.EngineError(w, r, err)
			return
		}
	}
	if body.EffectiveTo != nil {
		if patch.To, err = engine.ParseVigoreDate(*body.EffectiveTo); err != nil {
			s.EngineError(w, r, engine.InvalidValue("effective_to", "data non valida: usa AAAA-MM-GG"))
			return
		}
		patch.ClearTo = patch.To == nil
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*engine.ProcessInfo, error) {
		return s.Engine.InForceSet(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), n, patch)
	})
}

// listGuides elenca le guide allegate a un processo o alle sue fasi.
func (s *Server) listGuides(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (guideListResponse, error) {
		list, err := s.Engine.Guides(r.Context(), tx, r.PathValue("ref"))
		return guideListResponse{Items: list}, err
	})
}

// createGuide allega una guida al processo o a una sua fase.
func (s *Server) createGuide(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in engine.GuideInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*engine.Guide, error) {
		return s.Engine.CreateGuide(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in)
	})
}

// updateGuide sostituisce i dati di una guida di un processo.
func (s *Server) updateGuide(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in engine.GuideInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*engine.Guide, error) {
		return s.Engine.UpdateGuide(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), r.PathValue("id"), in)
	})
}

// deleteGuide toglie una guida da un processo.
func (s *Server) deleteGuide(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (struct{}, error) {
		return struct{}{}, s.Engine.DeleteGuide(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), r.PathValue("id"))
	})
}
