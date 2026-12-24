package setup

import (
	"net/http"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/modules/setup"
	"regia/internal/platform/auth"
	"regia/internal/platform/rbac"
)

// Lo stato di avanzamento non concede permessi e non pubblica configurazioni.
// La delega deve esistere ancora e appartenere al membro o a uno dei suoi gruppi.
type launchTask = setup.Assignment

// launchTasks elenca gli incarichi di configurazione affidati alla persona che chiama (GET) o ne cambia lo stato (POST).
// Con POST indica delega, revisione e nuovo stato; se la revisione non è più quella attesa la richiesta è respinta. Lo stato di avanzamento non concede permessi e non pubblica configurazioni.
func (s *Server) launchTasks(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	ctx := r.Context()
	write := r.Method == http.MethodPost
	admin := p.Can(rbac.TenantAdmin)
	var in launchTask
	if write {
		if !shared.DecodeJSON(w, r, &in) {
			return
		}
		if !engine.IsUUID(in.Owner) || in.Revision < 0 {
			shared.ValidationProblem(w, r, "owner", "Delega non valida")
			return
		}
	}
	shared.TenantJSON(s.State, w, r, p, !write, 200, func(tx pgx.Tx) (any, error) {
		if write {
			n, err := setup.ChangeAssignment(ctx, tx, p.MemberID, in.Owner, in.Revision, in.State, admin)
			if err != nil {
				return nil, err
			}
			if n != 1 {
				return nil, engine.InvalidCode("validation.setup.stale", "revision", "Configurazione aggiornata da un altro utente. Ricarica prima di continuare.")
			}
			if err = setupAudit(ctx, tx, r, p, "setup.step.assignment", assignmentPayload{Owner: in.Owner, State: in.State, Revision: in.Revision}); err != nil {
				return nil, err
			}
		}
		items, err := setup.Assignments(ctx, tx, p.MemberID, admin)
		return assignmentList{Items: items}, err
	})
}
