package demand

import (
	"net/http"

	pgx "github.com/jackc/pgx/v5"

	dai "regia/internal/ai/discovery"
	"regia/internal/ai/impacts"
	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/platform/auth"
)

// Applicazioni citate dal documento da cui la richiesta è nata, e sintesi delle modifiche di un impatto proposto.
func (s *Server) citedAppRoutes(mux *http.ServeMux) {
	const cited, changes = "/api/v1/demand/cited-applications/{id}", "/api/v1/demand/requests/{ref}/ai-impacts/{id}/changes"
	mux.HandleFunc("PATCH "+cited, shared.InTenant(s.linkCitedApp))
	mux.HandleFunc("DELETE "+cited, shared.InTenant(s.dropCitedApp))
	mux.HandleFunc("PUT "+changes, shared.InTenant(s.writeImpactChanges))
	mux.HandleFunc("POST "+changes, shared.InTenant(s.describeImpactChanges))
}

// citedAppLink è l'applicazione del catalogo che corrisponde a quella citata.
type citedAppLink struct {
	ApplicationID string `json:"application_id"`
}

// linkCitedApp collega un'applicazione citata a quella del catalogo. Se va creata o cambiata diventa un impatto proposto:
// lo conferma chi fa l'analisi.
func (s *Server) linkCitedApp(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in citedAppLink
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	s.change(w, r, p, func(tx pgx.Tx, actor engine.Actor) error {
		app, request, err := s.Architecture.LinkCitedApp(r.Context(), tx, actor, r.PathValue("id"), in.ApplicationID)
		if err != nil || !app.ToChange() {
			return err
		}
		return dai.ProposeImpacts(r.Context(), tx, request, actor.MemberID,
			[]dai.ImpactHint{{ApplicationID: *app.ApplicationID, Reason: app.Note, New: app.Effect == "new"}})
	})
}

// dropCitedApp toglie dall'elenco un'applicazione che non c'entra.
func (s *Server) dropCitedApp(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	s.change(w, r, p, func(tx pgx.Tx, actor engine.Actor) error {
		return s.Architecture.DropCitedApp(r.Context(), tx, actor, r.PathValue("id"))
	})
}

// impactChanges è la sintesi delle modifiche, in Markdown; vuota la toglie.
type impactChanges struct {
	Changes string `json:"changes"`
}

func (s *Server) impactWriter() impacts.Writer {
	return impacts.Writer{Models: s.Assistant, Store: s.DB, Engine: s.Engine}
}

// writeImpactChanges scrive a mano la sintesi delle modifiche di un impatto proposto.
func (s *Server) writeImpactChanges(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in impactChanges
	if !shared.DecodeJSON(w, r, &in) || !s.impAIGate(w, r, p) {
		return
	}
	s.AiTx(w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		return s.impactWriter().Write(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), r.PathValue("id"), in.Changes)
	})
}

// describeImpactChanges chiede all'AI la sintesi delle modifiche di un impatto proposto.
func (s *Server) describeImpactChanges(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	if !s.impAIGate(w, r, p) {
		return
	}
	res, err := s.impactWriter().Describe(r.Context(), p.TenantID, shared.ActorOf(r, p), s.MemberLang(r, p), r.PathValue("ref"), r.PathValue("id"))
	if err != nil {
		s.AiError(w, r, err)
		return
	}
	shared.WriteJSON(w, http.StatusOK, res)
}
