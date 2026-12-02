package api

import (
	"net/http"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/platform/audit"
	"regia/internal/platform/auth"
)

// Archiviare un team (verifica di usabilità, F20): i doppioni dell'import e i team sciolti
// escono da elenchi, selettori, board e capacità; la storia (ore, assegnazioni) resta. Un team
// che possiede ancora applicazioni non si archivia: prima si passano a un altro team.
// Chi può: come chi modifica i team (architecture.write o l'amministratore).
//
//	GET  /api/v1/teams/archived              i team archiviati
//	POST /api/v1/teams/{id}/archive          {archived: true|false}

// ArchivedTeam è un team archiviato.
type ArchivedTeam struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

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
		rows, err := tx.Query(r.Context(), `select id::text, name from teams where archived order by lower(name)`)
		if err != nil {
			return nil, err
		}
		items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[ArchivedTeam])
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
		var name string
		var archived bool
		if err := tx.QueryRow(ctx, `select name, archived from teams where id = $1 for update`, id).Scan(&name, &archived); err != nil {
			if err == pgx.ErrNoRows {
				return nil, engine.ErrNotFound
			}
			return nil, err
		}
		if archived == in.Archived {
			return nil, nil
		}
		if in.Archived {
			var apps int
			if err := tx.QueryRow(ctx, `select count(*) from ext_application a join elements e on e.tenant_id = a.tenant_id and e.id = a.element_id
				where a.owner_team_id = $1 and e.deleted_at is null`, id).Scan(&apps); err != nil {
				return nil, err
			}
			if apps > 0 {
				return nil, engine.InvalidParams("validation.team.archive_apps", "id", map[string]any{"count": apps},
					"il team possiede %d applicazioni: passale prima a un altro team", apps)
			}
		}
		if _, err := tx.Exec(ctx, `update teams set archived = $2 where id = $1`, id, in.Archived); err != nil {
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
