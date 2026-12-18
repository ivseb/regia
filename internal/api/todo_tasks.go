package api

import (
	"context"
	"net/http"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/todo"
	"regia/internal/modules/work"
	"regia/internal/platform/auth"
)

// «Partenza e Da fare»: il lavoro che aspetta la persona e che «Da fare» non
// mostrava ancora, ognuno con il pulsante che porta dove si fa.
//
//	risks       rischi da valutare o da trattare, per il titolare e per il comitato che li valuta
//	meetings    sedute da preparare, convocare, registrare e verbalizzare (presidente e segretario)
//	audit_watch richieste dell'auditor aperte nel perimetro, in sola lettura per la compliance
//
// In più: la richiesta approvata il cui progetto è appena nato non propone «Avvia l'esecuzione» ma
// «Imposta il progetto» (projectToSetUp), e dopo «Accetta il work package» «Da fare» dice quale epic
// è nato e su quale board (GET /api/v1/todo/born-epics/{ref}).

// ---------------------------------------------------------------------
// Rischi da valutare o da trattare

// ---------------------------------------------------------------------
// Sedute degli organi

// ---------------------------------------------------------------------
// Richieste dell'auditor nel perimetro (sola lettura)

func (s *Server) todoAuditWatch(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]todoItem, error) {
	if s.grc == nil {
		return nil, nil
	}
	reqs, err := s.grc.OpenRequests(ctx, tx, actor)
	if err != nil {
		return nil, err
	}
	var out []todoItem
	for _, q := range reqs {
		at := q.RequestedAt
		out = append(out, todoItem{Kind: "audit_watch", ID: q.ID, Title: q.Title, Context: q.Control.Title, ContextKey: q.Control.Key, ContextID: q.Control.ID,
			Due: q.Due, Late: q.Overdue, By: q.RequestedBy, Since: &at, Note: q.Engagement, Assignee: q.Assignee})
	}
	return out, nil
}

// ---------------------------------------------------------------------
// Progetto appena nato dalla richiesta

// ---------------------------------------------------------------------
// Epic nati da un work package

// bornEpics: gli epic del work package (o del suo impatto), con la board su cui stanno. Dopo
// «Accetta il work package» «Da fare» porta all'epic appena nato, dove si aggiungono le story.
func (s *Server) bornEpics(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		ctx := r.Context()
		el, err := s.eng.Get(ctx, tx, actorOf(r, p), r.PathValue("ref"))
		if err != nil {
			return nil, err
		}
		ids, err := work.EpicsOfWorkPackage(ctx, tx, el.ID)
		if err != nil {
			return nil, err
		}
		items, err := todo.BornEpics(ctx, tx, ids)
		if items == nil {
			items = []todo.BornEpic{}
		}
		return map[string]any{"items": items}, err
	})
}

// ---------------------------------------------------------------------
// Menu: «Comitati» per chi siede in un organo

// sitsInBody: il membro è presidente, segretario o membro di un organo attivo.
func sitsInBody(ctx context.Context, tx pgx.Tx, memberID string) (bool, error) {
	bodies, err := bodiesOf(ctx, tx, memberID)
	return len(bodies) > 0, err
}
