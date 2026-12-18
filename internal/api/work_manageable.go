package api

import (
	"net/http"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/notify"
	"regia/internal/modules/work"
	"regia/internal/platform/audit"
	"regia/internal/platform/auth"
)

// Il lavoro si gestisce dalla scheda (modules/work/manageable.go): scadenza, etichette, eliminazione,
// spostamento in un altro team, cambio di tipo; e chi segue un elemento.

func (s *Server) workGestibileRoutes(mux *http.ServeMux) {
	mux.HandleFunc("PUT /api/v1/work/elements/{ref}/due", inTenant(s.workSetDue))
	mux.HandleFunc("GET /api/v1/work/elements/{ref}/labels", inTenant(s.workLabelsOf))
	mux.HandleFunc("PUT /api/v1/work/elements/{ref}/labels", inTenant(s.workSetLabels))
	mux.HandleFunc("GET /api/v1/work/labels", inTenant(s.workLabelList))
	mux.HandleFunc("PUT /api/v1/work/labels/{id}", inTenant(s.workLabelRename))
	mux.HandleFunc("DELETE /api/v1/work/labels/{id}", inTenant(s.workLabelDelete))
	mux.HandleFunc("GET /api/v1/work/elements/{ref}/deletion", inTenant(s.workDeletion))
	mux.HandleFunc("GET /api/v1/work/elements/{ref}/move", inTenant(s.workMoveOptions))
	mux.HandleFunc("POST /api/v1/work/elements/{ref}/move", inTenant(s.workMoveSpace))
	mux.HandleFunc("GET /api/v1/work/elements/{ref}/change-type", inTenant(s.workTypeChoices))
	mux.HandleFunc("POST /api/v1/work/elements/{ref}/change-type", inTenant(s.workChangeType))
	mux.HandleFunc("GET /api/v1/elements/{id}/watchers", inTenant(s.watchersList))
	mux.HandleFunc("POST /api/v1/elements/{id}/watchers", inTenant(s.watchersAdd))
	mux.HandleFunc("DELETE /api/v1/elements/{id}/watchers/{member}", inTenant(s.watchersRemove))
}

func (s *Server) workSetDue(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Due string `json:"due"` // YYYY-MM-DD; vuoto = nessuna scadenza
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*engine.Element, error) {
		return s.work.SetDue(r.Context(), tx, actorOf(r, p), r.PathValue("ref"), in.Due)
	})
}

func (s *Server) workLabelsOf(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*work.ElementLabels, error) {
		return s.work.LabelsOf(r.Context(), tx, actorOf(r, p), r.PathValue("ref"))
	})
}

func (s *Server) workSetLabels(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Add    []string `json:"add"`
		Remove []string `json:"remove"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*work.ElementLabels, error) {
		return s.work.SetLabels(r.Context(), tx, actorOf(r, p), r.PathValue("ref"), in.Add, in.Remove)
	})
}

func (s *Server) workLabelList(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.work.Labels(r.Context(), tx, actorOf(r, p))
		return map[string]any{"items": items}, err
	})
}

func (s *Server) workLabelRename(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Name string `json:"name"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*work.LabelUse, error) {
		return s.work.RenameLabel(r.Context(), tx, actorOf(r, p), r.PathValue("id"), in.Name)
	})
}

func (s *Server) workLabelDelete(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, s.work.DeleteLabel(r.Context(), tx, actorOf(r, p), r.PathValue("id"))
	})
}

func (s *Server) workDeletion(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*work.DeleteInfo, error) {
		return s.work.DeletionOf(r.Context(), tx, actorOf(r, p), r.PathValue("ref"))
	})
}

func (s *Server) workMoveOptions(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*work.MoveInfo, error) {
		return s.work.MoveOptions(r.Context(), tx, actorOf(r, p), r.PathValue("ref"))
	})
}

func (s *Server) workMoveSpace(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Space string `json:"space"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*engine.Element, error) {
		return s.work.MoveToSpace(r.Context(), tx, actorOf(r, p), r.PathValue("ref"), in.Space)
	})
}

func (s *Server) workTypeChoices(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.work.TypeChoices(r.Context(), tx, actorOf(r, p), r.PathValue("ref"))
		return map[string]any{"items": items}, err
	})
}

func (s *Server) workChangeType(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Type string `json:"type"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*engine.Element, error) {
		return s.work.ChangeType(r.Context(), tx, actorOf(r, p), r.PathValue("ref"), in.Type)
	})
}

// ---------------------------------------------------------------------------
// Chi segue

// WatchersView: chi segue l'elemento e se chi guarda può aggiungere o togliere altri.
type WatchersView struct {
	Items     []notify.Follower `json:"items"`
	CanManage bool              `json:"can_manage"`
}

// canManageWatchers: chi può scrivere l'elemento (element.write, il referente del team per il lavoro).
func (s *Server) canManageWatchers(r *http.Request, tx pgx.Tx, actor engine.Actor, el *engine.Element) (bool, error) {
	if actor.Has("element.write") {
		return true, nil
	}
	return s.work.CanWorkIn(r.Context(), tx, actor, el.SpaceID)
}

func (s *Server) watchersView(r *http.Request, tx pgx.Tx, actor engine.Actor, el *engine.Element) (*WatchersView, error) {
	items, err := notify.Followers(r.Context(), tx, el.ID)
	if err != nil {
		return nil, err
	}
	can, err := s.canManageWatchers(r, tx, actor, el)
	return &WatchersView{Items: items, CanManage: can}, err
}

func (s *Server) watchersList(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*WatchersView, error) {
		actor := actorOf(r, p)
		el, err := s.eng.Get(r.Context(), tx, actor, r.PathValue("id"))
		if err != nil {
			return nil, err
		}
		return s.watchersView(r, tx, actor, el)
	})
}

func (s *Server) watchersAdd(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		MemberID string `json:"member_id"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*WatchersView, error) {
		ctx, actor := r.Context(), actorOf(r, p)
		el, err := s.eng.Get(ctx, tx, actor, r.PathValue("id"))
		if err != nil {
			return nil, err
		}
		if can, err := s.canManageWatchers(r, tx, actor, el); err != nil {
			return nil, err
		} else if !can {
			return nil, engine.ErrForbidden
		}
		if in.MemberID == "" {
			return nil, engine.Required("member_id", "scegli una persona")
		}
		var ok bool
		if err := tx.QueryRow(ctx, `select exists (select 1 from members where id::text = $1 and status = 'active')`, in.MemberID).Scan(&ok); err != nil {
			return nil, err
		}
		if !ok {
			return nil, engine.InvalidCode("validation.member_not_found", "member_id", "membro inesistente o non attivo")
		}
		// Chi segue deve poter leggere: altrimenti seguirebbe qualcosa che non vede.
		if can, err := notify.MemberCanRead(ctx, tx, el.ID, in.MemberID); err != nil {
			return nil, err
		} else if !can {
			return nil, engine.InvalidCode("validation.watcher_cannot_read", "member_id", "questa persona non può leggere l'elemento")
		}
		if err := notify.Watch(ctx, tx, el.ID, in.MemberID, true); err != nil {
			return nil, err
		}
		if err := audit.Append(ctx, tx, audit.Event{Action: "element.watcher_add", EntityType: el.TypeKey, EntityID: el.ID,
			ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP,
			Payload: map[string]any{"key": el.Key, "member_id": in.MemberID}}); err != nil {
			return nil, err
		}
		return s.watchersView(r, tx, actor, el)
	})
}

func (s *Server) watchersRemove(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*WatchersView, error) {
		ctx, actor := r.Context(), actorOf(r, p)
		el, err := s.eng.Get(ctx, tx, actor, r.PathValue("id"))
		if err != nil {
			return nil, err
		}
		member := r.PathValue("member")
		var known bool
		if err := tx.QueryRow(ctx, `select exists (select 1 from members where id::text = $1)`, member).Scan(&known); err != nil {
			return nil, err
		}
		if !known {
			return nil, engine.NotFound("member", "member", "membro inesistente")
		}
		if member != p.MemberID {
			if can, err := s.canManageWatchers(r, tx, actor, el); err != nil {
				return nil, err
			} else if !can {
				return nil, engine.ErrForbidden
			}
		}
		if err := notify.Watch(ctx, tx, el.ID, member, false); err != nil {
			return nil, err
		}
		if err := audit.Append(ctx, tx, audit.Event{Action: "element.watcher_remove", EntityType: el.TypeKey, EntityID: el.ID,
			ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP,
			Payload: map[string]any{"key": el.Key, "member_id": member, "self": member == p.MemberID}}); err != nil {
			return nil, err
		}
		return s.watchersView(r, tx, actor, el)
	})
}
