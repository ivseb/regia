package devsecops

import (
	"net/http"

	"github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/modules/devsecops"
	"regia/internal/modules/devsecops/contract"
	"regia/internal/modules/externals"
	"regia/internal/platform/auth"
	"regia/internal/platform/i18n"
)

// dsoPushExternalServices: gli indirizzi di servizi non nostri che la pipeline ha trovato in una parte di un'applicazione.
// Quelli che Regia non conosce entrano nel censimento, da descrivere.
func (s *Server) dsoPushExternalServices(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Format  string           `json:"format"`
		Service contract.Service `json:"service"`
		externals.Finding
	}
	if !decodePush(w, r, &in, &in.Format) {
		return
	}
	s.pushJSON(w, r, p, func(tx pgx.Tx) (*devsecops.Receipt, error) {
		ctx, actor := shared.LangCtx(r.Context(), tx, p), shared.ActorOf(r, p)
		ref, err := s.DevSecOps.EnsureService(ctx, tx, actor, in.Service, "pipeline", true)
		if err != nil {
			return nil, err
		}
		got, err := s.Externals.Receive(ctx, tx, actor, ref.ID, in.Finding)
		if err != nil {
			return nil, err
		}
		return &devsecops.Receipt{Kind: "external_services", ID: ref.ID, Service: ref.Name, ServiceID: ref.ID, Application: ref.AppID, Environment: in.Environment,
			Created: got.New > 0, Changed: got.Changed, Summary: i18n.Tc(ctx, "externals.received", i18n.P{
				"service": ref.Name, "known": got.Known, "new": got.New, "skipped": got.Skipped, "lost": got.Lost})}, nil
	})
}
