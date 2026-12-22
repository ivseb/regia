package architecture

import (
	"net/http"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/modules/architecture"
	"regia/internal/platform/audit"
	"regia/internal/platform/auth"
)

// ArchivedTeam è un team archiviato.
type ArchivedTeam = architecture.ArchivedTeam

// TeamArchiveRoutes registra le rotte per archiviare un team e consultare i team archiviati nell’organizzazione attiva.
func (s *Server) TeamArchiveRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/teams/archived", shared.InTenant(s.archivedTeams))
	mux.HandleFunc("POST /api/v1/teams/{id}/archive", shared.InTenant(s.archiveTeam))
}

func canEditTeams(a engine.Actor) bool { return a.Has("architecture.write") || a.Has("tenant.admin") }

// archivedTeams elenca i team archiviati.
// Serve il permesso di scrittura sull'architettura.
func (s *Server) archivedTeams(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		if !canEditTeams(shared.ActorOf(r, p)) {
			return nil, engine.ErrForbidden
		}
		items, err := architecture.ArchivedTeams(r.Context(), tx)
		if items == nil {
			items = []ArchivedTeam{}
		}
		return itemsResponse[ArchivedTeam]{Items: items}, err
	})
}

// archiveTeam archivia un team o lo ripristina, secondo `archived`.
// Un team che possiede ancora applicazioni non si può archiviare. L'operazione è registrata nel registro delle attività.
func (s *Server) archiveTeam(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in archiveTeamInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		ctx, actor, id := r.Context(), shared.ActorOf(r, p), r.PathValue("id")
		if !canEditTeams(actor) {
			return nil, engine.ErrForbidden
		}
		if !engine.IsUUID(id) {
			return nil, engine.ErrNotFound
		}
		name, archived, err := architecture.LockTeam(ctx, tx, id)
		if err != nil {
			if err == pgx.ErrNoRows {
				return nil, engine.ErrNotFound
			}
			return nil, err
		}
		if archived == in.Archived {
			return nil, nil
		}
		if in.Archived {
			apps, err := architecture.ApplicationsOwnedByTeam(ctx, tx, id)
			if err != nil {
				return nil, err
			}
			if apps > 0 {
				return nil, engine.InvalidParams("validation.team.archive_apps", "id", map[string]any{"count": apps},
					"il team possiede %d applicazioni: passale prima a un altro team", apps)
			}
		}
		if err := architecture.SetTeamArchived(ctx, tx, id, in.Archived); err != nil {
			return nil, err
		}
		action := "team.archive"
		if !in.Archived {
			action = "team.restore"
		}
		return nil, audit.AppendPayload(ctx, tx, audit.Event{Action: action, EntityType: "team", EntityID: id,
			ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, teamNamePayload{Name: name})
	})
}
