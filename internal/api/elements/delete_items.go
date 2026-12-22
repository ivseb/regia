package elements

import (
	"context"
	"net/http"
	"slices"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/platform/audit"
	"regia/internal/platform/auth"
	"regia/internal/platform/sqlval"
)

var deletablePerm = map[string]string{
	"application":   "architecture.write",
	"logical_asset": "architecture.write",
	"risk":          "risk.admin",
	"ict_provider":  "risk.admin",
	"control":       "grc.admin",
}

// DeletionBlocker è un motivo per non eliminare: un codice e quante cose lo causano.
type DeletionBlocker = engine.DeletionBlocker

// DeletionCheck dice se l'elemento si elimina.
type DeletionCheck struct {
	Allowed   bool              `json:"allowed"`    // tipo eliminabile e permesso dell'attore
	CanDelete bool              `json:"can_delete"` // allowed e nessun blocco
	Blockers  []DeletionBlocker `json:"blockers"`
	Relations int               `json:"relations"` // collegamenti che si tolgono
}

// ElementDeletionRoutes espone nello stesso perimetro dell’organizzazione l’anteprima degli effetti e la cancellazione dell’elemento.
func (s *Server) ElementDeletionRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/elements/{ref}/deletion", shared.InTenant(s.elementDeletion))
	mux.HandleFunc("DELETE /api/v1/elements/{ref}", shared.InTenant(s.deleteElement))
}

func (s *Server) checkDeletion(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element) (*DeletionCheck, error) {
	c := &DeletionCheck{Blockers: []DeletionBlocker{}}
	perm, ok := deletablePerm[el.TypeKey]
	c.Allowed = ok && (actor.Has("tenant.admin") || actor.Has(perm))
	if !ok {
		return c, nil
	}
	blockers, err := engine.ElementHistoryBlockers(ctx, tx, el.ID)
	if err != nil {
		return nil, err
	}
	c.Blockers = append(c.Blockers, blockers...)
	if c.Relations, err = engine.CountElementRelations(ctx, tx, el.ID); err != nil {
		return nil, err
	}
	// Un collegamento è già un uso (un fornitore che serve un'applicazione, un rischio sull'asset).
	if c.Relations > 0 {
		c.Blockers = append(c.Blockers, DeletionBlocker{Code: "relations", Count: c.Relations})
	}
	// Fuori dalla fase iniziale (in lavorazione, chiuso) l'elemento ha già un percorso: non è un errore di inserimento.
	initial, err := s.Engine.InInitialPhase(ctx, tx, el)
	if err != nil {
		return nil, err
	}
	if !initial {
		c.Blockers = append(c.Blockers, DeletionBlocker{Code: "phase", Count: 1})
	}
	c.CanDelete = c.Allowed && len(c.Blockers) == 0
	return c, nil
}

// elementDeletion dice se l'elemento si può eliminare.
// La risposta elenca gli ostacoli (`blockers`), per esempio un elemento già fuori dalla fase iniziale.
func (s *Server) elementDeletion(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*DeletionCheck, error) {
		actor := shared.ActorOf(r, p)
		el, err := s.Engine.Get(r.Context(), tx, actor, r.PathValue("ref"))
		if err != nil {
			return nil, err
		}
		return s.checkDeletion(r.Context(), tx, actor, el)
	})
}

// deleteElement elimina un elemento.
// Risponde 403 se la persona non può farlo e 422 se il tipo non si elimina da qui; gli ostacoli sono gli stessi che elenca `GET /elements/{ref}/deletion`.
func (s *Server) deleteElement(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		ctx, actor := r.Context(), shared.ActorOf(r, p)
		el, err := s.Engine.Get(ctx, tx, actor, r.PathValue("ref"))
		if err != nil {
			return nil, err
		}
		c, err := s.checkDeletion(ctx, tx, actor, el)
		if err != nil {
			return nil, err
		}
		if _, ok := deletablePerm[el.TypeKey]; !ok {
			return nil, engine.InvalidParams("validation.element.delete_type", "ref", map[string]any{"type": el.TypeName},
				"%s non si elimina da qui: chiudilo con il suo processo", el.TypeName)
		}
		if !c.Allowed {
			return nil, engine.ErrForbidden
		}
		if len(c.Blockers) > 0 {
			codes := []string{}
			for _, b := range c.Blockers {
				codes = append(codes, b.Code)
			}
			slices.Sort(codes)
			return nil, engine.InvalidParams("validation.element.delete_history", "ref", map[string]any{"key": el.Key},
				"%s ha una storia (%v): non si elimina, chiudilo con il suo processo", el.Key, codes)
		}
		removed, err := engine.DeleteElementRelations(ctx, tx, el.ID)
		if err != nil {
			return nil, err
		}
		if err := engine.MarkElementDeleted(ctx, tx, el.ID, sqlval.OptionalString(actor.MemberID)); err != nil {
			return nil, err
		}
		return nil, audit.AppendPayload(ctx, tx, audit.Event{Action: "element.delete", EntityType: el.TypeKey, EntityID: el.ID,
			ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP},
			deleteElementAudit{Key: el.Key, Title: el.Title, RelationsRemoved: removed})
	})
}
