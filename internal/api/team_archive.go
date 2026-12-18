package api

import (
	"net/http"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/architecture"
	"regia/internal/platform/audit"
	"regia/internal/platform/auth"
)

// Archiviare un team: i doppioni dell'import e i team sciolti
// escono da elenchi, selettori, board e capacità; la storia (ore, assegnazioni) resta. Un team
// che possiede ancora applicazioni non si archivia: prima si passano a un altro team.
// Chi può: come chi modifica i team (architecture.write o l'amministratore).
//
//	GET  /api/v1/teams/archived              i team archiviati
//	POST /api/v1/teams/{id}/archive          {archived: true|false}

// ArchivedTeam è un team archiviato.
type ArchivedTeam = architecture.ArchivedTeam

func (s *Server) teamArchiveRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/teams/archived", inTenant(s.archivedTeams))
	mux.HandleFunc("POST /api/v1/teams/{id}/archive", inTenant(s.archiveTeam))
}

func canEditTeams(a engine.Actor) bool { return a.Has("architecture.write") || a.Has("tenant.admin") }

func (s *Server) archivedTeams(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		if !canEditTeams(actorOf(r, p)) {
			return nil, engine.ErrForbidden
		}
		items, err := architecture.ArchivedTeams(r.Context(), tx)
		if items == nil {
			items = []ArchivedTeam{}
		}
		return map[string]any{"items": items}, err
	})
}

func (s *Server) archiveTeam(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Archived bool `json:"archived"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		ctx, actor, id := r.Context(), actorOf(r, p), r.PathValue("id")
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
		return nil, audit.Append(ctx, tx, audit.Event{Action: action, EntityType: "team", EntityID: id,
			ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP, Payload: map[string]any{"name": name}})
	})
}
