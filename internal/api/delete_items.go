package api

import (
	"context"
	"net/http"
	"slices"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/platform/audit"
	"regia/internal/platform/auth"
)

// Eliminare gli elementi di catalogo rimasti: applicazioni, asset
// logici, rischi, controlli e fornitori ICT creati per errore o doppi dopo un import.
//
// Si elimina solo ciò che non ha storia: ancora nella fase iniziale, senza collegamenti, commenti, allegati, approvazioni, ore, elementi
// figli, evidenze (per un controllo) o rilasci in produzione (per un'applicazione). Chi ha storia
// si chiude con il suo processo, così resta tracciato. L'eliminazione è logica (deleted_at, come
// per i lavori): l'elemento sparisce dagli elenchi e dalle ricerche, il registro di audit dice chi
// e quando; i collegamenti con gli altri elementi si tolgono e il loro numero resta nell'audit.
//
//	GET    /api/v1/elements/{ref}/deletion   si può eliminare? e cosa lo impedisce
//	DELETE /api/v1/elements/{ref}            elimina
//
// Chi può: l'amministratore; per tipo, chi gestisce il catalogo (architecture.write per
// applicazioni e asset, risk.admin per rischi e fornitori, grc.admin per i controlli).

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

func (s *Server) elementDeletionRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/elements/{ref}/deletion", inTenant(s.elementDeletion))
	mux.HandleFunc("DELETE /api/v1/elements/{ref}", inTenant(s.deleteElement))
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
	initial, err := s.eng.InInitialPhase(ctx, tx, el)
	if err != nil {
		return nil, err
	}
	if !initial {
		c.Blockers = append(c.Blockers, DeletionBlocker{Code: "phase", Count: 1})
	}
	c.CanDelete = c.Allowed && len(c.Blockers) == 0
	return c, nil
}

func (s *Server) elementDeletion(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*DeletionCheck, error) {
		actor := actorOf(r, p)
		el, err := s.eng.Get(r.Context(), tx, actor, r.PathValue("ref"))
		if err != nil {
			return nil, err
		}
		return s.checkDeletion(r.Context(), tx, actor, el)
	})
}

func (s *Server) deleteElement(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		ctx, actor := r.Context(), actorOf(r, p)
		el, err := s.eng.Get(ctx, tx, actor, r.PathValue("ref"))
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
		if err := engine.MarkElementDeleted(ctx, tx, el.ID, nullIfEmpty(actor.MemberID)); err != nil {
			return nil, err
		}
		return nil, audit.Append(ctx, tx, audit.Event{Action: "element.delete", EntityType: el.TypeKey, EntityID: el.ID,
			ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP,
			Payload: map[string]any{"key": el.Key, "title": el.Title, "relations_removed": removed}})
	})
}

// nullIfEmpty: stringa vuota → null (colonne uuid).
func nullIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}
