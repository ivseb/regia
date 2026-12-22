package work

import (
	"net/http"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/engine/notify"
	"regia/internal/modules/work"
	"regia/internal/platform/admin"
	"regia/internal/platform/audit"
	"regia/internal/platform/auth"
)

func (s *Server) manageableWorkRoutes(mux *http.ServeMux) {
	mux.HandleFunc("PUT /api/v1/work/elements/{ref}/due", shared.InTenant(s.workSetDue))
	mux.HandleFunc("GET /api/v1/work/elements/{ref}/labels", shared.InTenant(s.workLabelsOf))
	mux.HandleFunc("PUT /api/v1/work/elements/{ref}/labels", shared.InTenant(s.workSetLabels))
	mux.HandleFunc("GET /api/v1/work/labels", shared.InTenant(s.workLabelList))
	mux.HandleFunc("PUT /api/v1/work/labels/{id}", shared.InTenant(s.workLabelRename))
	mux.HandleFunc("DELETE /api/v1/work/labels/{id}", shared.InTenant(s.workLabelDelete))
	mux.HandleFunc("GET /api/v1/work/elements/{ref}/deletion", shared.InTenant(s.workDeletion))
	mux.HandleFunc("GET /api/v1/work/elements/{ref}/move", shared.InTenant(s.workMoveOptions))
	mux.HandleFunc("POST /api/v1/work/elements/{ref}/move", shared.InTenant(s.workMoveSpace))
	mux.HandleFunc("GET /api/v1/work/elements/{ref}/change-type", shared.InTenant(s.workTypeChoices))
	mux.HandleFunc("POST /api/v1/work/elements/{ref}/change-type", shared.InTenant(s.workChangeType))
	mux.HandleFunc("GET /api/v1/elements/{id}/watchers", shared.InTenant(s.watchersList))
	mux.HandleFunc("POST /api/v1/elements/{id}/watchers", shared.InTenant(s.watchersAdd))
	mux.HandleFunc("DELETE /api/v1/elements/{id}/watchers/{member}", shared.InTenant(s.watchersRemove))
}

// workSetDue imposta (AAAA-MM-GG) o toglie, se vuota, la scadenza di una storia, un task o un bug.
func (s *Server) workSetDue(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Due string `json:"due"` // YYYY-MM-DD; vuoto = nessuna scadenza
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*engine.Element, error) {
		return s.Work.SetDue(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in.Due)
	})
}

// workLabelsOf elenca le etichette di un elemento.
func (s *Server) workLabelsOf(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*work.ElementLabels, error) {
		return s.Work.LabelsOf(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
	})
}

// workSetLabels aggiunge e toglie etichette a un elemento.
func (s *Server) workSetLabels(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Add    []string `json:"add"`
		Remove []string `json:"remove"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*work.ElementLabels, error) {
		return s.Work.SetLabels(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in.Add, in.Remove)
	})
}

// workLabelList elenca le etichette con il numero di elementi che le usano.
func (s *Server) workLabelList(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.Work.Labels(r.Context(), tx, shared.ActorOf(r, p))
		return itemsDTO[work.LabelUse]{Items: items}, err
	})
}

// workLabelRename rinomina un'etichetta.
func (s *Server) workLabelRename(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Name string `json:"name"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*work.LabelUse, error) {
		return s.Work.RenameLabel(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in.Name)
	})
}

// workLabelDelete elimina un'etichetta.
func (s *Server) workLabelDelete(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, s.Work.DeleteLabel(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

// workDeletion descrive che cosa comporta eliminare un elemento di lavoro, senza eliminarlo.
func (s *Server) workDeletion(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*work.DeleteInfo, error) {
		return s.Work.DeletionOf(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
	})
}

// workMoveOptions elenca gli spazi in cui si può spostare un elemento.
func (s *Server) workMoveOptions(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*work.MoveInfo, error) {
		return s.Work.MoveOptions(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
	})
}

// workMoveSpace sposta un elemento in un altro spazio: la chiave cambia e la vecchia continua ad aprirlo.
func (s *Server) workMoveSpace(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Space string `json:"space"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*engine.Element, error) {
		return s.Work.MoveToSpace(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in.Space)
	})
}

// workTypeChoices elenca i tipi di lavoro verso cui si può cambiare un elemento.
func (s *Server) workTypeChoices(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.Work.TypeChoices(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
		return itemsDTO[work.TypeChoice]{Items: items}, err
	})
}

// workChangeType cambia il tipo di un elemento di lavoro, rispettando i vincoli di gerarchia; il processo è quello del nuovo tipo.
func (s *Server) workChangeType(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Type string `json:"type"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*engine.Element, error) {
		return s.Work.ChangeType(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in.Type)
	})
}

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
	return s.Work.CanWorkIn(r.Context(), tx, actor, el.SpaceID)
}

func (s *Server) watchersView(r *http.Request, tx pgx.Tx, actor engine.Actor, el *engine.Element) (*WatchersView, error) {
	items, err := notify.Followers(r.Context(), tx, el.ID)
	if err != nil {
		return nil, err
	}
	can, err := s.canManageWatchers(r, tx, actor, el)
	return &WatchersView{Items: items, CanManage: can}, err
}

// watchersList elenca chi segue un elemento.
func (s *Server) watchersList(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*WatchersView, error) {
		actor := shared.ActorOf(r, p)
		el, err := s.Engine.Get(r.Context(), tx, actor, r.PathValue("id"))
		if err != nil {
			return nil, err
		}
		return s.watchersView(r, tx, actor, el)
	})
}

// watchersAdd aggiunge una persona tra chi segue un elemento. Serve poter gestire chi segue; la persona deve essere attiva e poter leggere l'elemento.
func (s *Server) watchersAdd(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		MemberID string `json:"member_id"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*WatchersView, error) {
		ctx, actor := r.Context(), shared.ActorOf(r, p)
		el, err := s.Engine.Get(ctx, tx, actor, r.PathValue("id"))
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
		ok, err := admin.ActiveMemberExists(ctx, tx, in.MemberID)
		if err != nil {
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
		if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "element.watcher_add", EntityType: el.TypeKey, EntityID: el.ID,
			ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP},
			watcherAddAuditDTO{Key: el.Key, MemberID: in.MemberID}); err != nil {
			return nil, err
		}
		return s.watchersView(r, tx, actor, el)
	})
}

// watchersRemove toglie una persona da chi segue un elemento. Ognuno può togliere se stesso; per gli altri serve poter gestire chi segue.
func (s *Server) watchersRemove(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*WatchersView, error) {
		ctx, actor := r.Context(), shared.ActorOf(r, p)
		el, err := s.Engine.Get(ctx, tx, actor, r.PathValue("id"))
		if err != nil {
			return nil, err
		}
		member := r.PathValue("member")
		known, err := admin.MemberExists(ctx, tx, member)
		if err != nil {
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
		if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "element.watcher_remove", EntityType: el.TypeKey, EntityID: el.ID,
			ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP},
			watcherRemoveAuditDTO{Key: el.Key, MemberID: member, Self: member == p.MemberID}); err != nil {
			return nil, err
		}
		return s.watchersView(r, tx, actor, el)
	})
}
