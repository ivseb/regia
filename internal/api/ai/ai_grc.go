package ai

import (
	"net/http"

	"regia/internal/ai"
	"regia/internal/api/shared"
	"regia/internal/modules/grc"
	"regia/internal/platform/auth"
)

func aiHandler[In any, Out any](s *Server, fn func(r *http.Request, p *auth.Principal, in In) (Out, error)) func(http.ResponseWriter, *http.Request, *auth.Principal) {
	return func(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
		var in In
		if !shared.DecodeJSON(w, r, &in) {
			return
		}
		out, err := fn(r, p, in)
		if err != nil {
			s.AiError(w, r, err)
			return
		}
		shared.WriteJSON(w, http.StatusOK, out)
	}
}

// aiGRCMap propone i collegamenti tra evidenze e controlli di conformità; non collega niente da sola.
func (s *Server) aiGRCMap(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	aiHandler(s, func(r *http.Request, p *auth.Principal, in ai.GRCMapInput) (*ai.GRCMapResult, error) {
		return s.Assistant.GRCMap(r.Context(), p.TenantID, shared.ActorOf(r, p), s.MemberLang(r, p), in)
	})(w, r, p)
}

// aiGRCDecide applica o scarta una proposta di collegamento tra evidenza e controllo. Collega solo con i permessi di chi decide (`grc.admin` o responsabile del controllo).
func (s *Server) aiGRCDecide(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	aiHandler(s, func(r *http.Request, p *auth.Principal, in ai.GRCDecision) (*grc.LinkResult, error) {
		return s.Assistant.GRCDecide(r.Context(), p.TenantID, shared.ActorOf(r, p), in)
	})(w, r, p)
}

// aiGRCDraft scrive la bozza di una policy o di un runbook; non salva niente.
func (s *Server) aiGRCDraft(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	aiHandler(s, func(r *http.Request, p *auth.Principal, in ai.GRCDraftInput) (*ai.GRCDraftResult, error) {
		return s.Assistant.GRCDraft(r.Context(), p.TenantID, shared.ActorOf(r, p), s.MemberLang(r, p), in)
	})(w, r, p)
}

// aiGRCDraftSave salva la bozza di policy o runbook rivista dalla persona.
func (s *Server) aiGRCDraftSave(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	aiHandler(s, func(r *http.Request, p *auth.Principal, in ai.GRCDraftSave) (*ai.GRCSaved, error) {
		return s.Assistant.GRCSaveDraft(r.Context(), p.TenantID, shared.ActorOf(r, p), in)
	})(w, r, p)
}

// aiGRCNotice prepara la bozza della notifica DORA di un incidente. Serve `incident.manage`.
func (s *Server) aiGRCNotice(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	aiHandler(s, func(r *http.Request, p *auth.Principal, in ai.GRCNoticeInput) (*ai.GRCNoticeResult, error) {
		return s.Assistant.GRCNotice(r.Context(), p.TenantID, shared.ActorOf(r, p), s.MemberLang(r, p), in)
	})(w, r, p)
}

// aiGRCNoticeSave salva la bozza rivista come contenuto della notifica. Serve `incident.manage`; l'invio fuori da Regia si registra a parte.
func (s *Server) aiGRCNoticeSave(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	aiHandler(s, func(r *http.Request, p *auth.Principal, in ai.GRCNoticeSave) (*ai.GRCNoticeSaved, error) {
		return s.Assistant.GRCSaveNotice(r.Context(), p.TenantID, shared.ActorOf(r, p), in)
	})(w, r, p)
}
