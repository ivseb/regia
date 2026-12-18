package api

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops"
	"regia/internal/modules/todo"
	"regia/internal/platform/rbac"
)

// «Da fare» di ogni ruolo: ciò che non è lavoro mio ma
// che chi guarda deve sapere, senza gonfiare il totale.
//
//	stalled        i progetti di cui sono PM con un'approvazione ferma: quale, da quando, chi deve decidere
//	releases       rilasci pianificati e quelli in ritardo sulla data prevista (per chi gestisce i rilasci)
//	to_decide      le cose da decidere del DevSecOps (pannello «Da decidere»), per chi gestisce i rilasci o il DevSecOps
//	test_cycle     cicli di test aperti con casi non eseguiti dai colleghi del mio gruppo

type todoReleases struct {
	Planned int `json:"planned"`
	Late    int `json:"late"`
}

// todoDecide: quante cose chiedono una decisione nel DevSecOps e in quanti prodotti.
type todoDecide struct {
	Count    int `json:"count"`
	Products int `json:"products"`
	// Top: le prime cose da decidere (al massimo 3, già in ordine di urgenza): quale applicazione, quale versione,
	// che cosa si aspetta, con il pannello dove si decide.
	Top []devsecops.Decision `json:"top"`
}

// todoStalled: le approvazioni ferme sui miei progetti (engine/approval/stalled_projects.go).
func (s *Server) todoStalled(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]todoItem, error) {
	if s.approvals == nil || actor.MemberID == "" {
		return nil, nil
	}
	list, err := s.approvals.StalledProjects(ctx, tx, actor.MemberID)
	if err != nil {
		return nil, err
	}
	out := make([]todoItem, 0, len(list))
	for _, w := range list {
		since := w.Since
		it := todoItem{Kind: "project_stalled", ID: w.RequestID, Key: w.ElementKey, Title: w.Title, Context: w.ProjectTitle, ContextKey: w.ProjectKey,
			State: w.Stage, Note: w.Subject, Since: &since, Late: w.Overdue, Assignee: todo.JoinNames(w.Who)}
		if w.DueAt != nil {
			it.Due = w.DueAt.AddDate(0, 0, -1).Format("2006-01-02")
		}
		out = append(out, it)
	}
	ask, err := s.todoGateToAsk(ctx, tx, actor.MemberID)
	if err != nil {
		return nil, err
	}
	return append(out, ask...), nil
}

// todoGateToAsk: il cancello della fase corrente che si può chiedere e non è stato chiesto, sui progetti di cui
// sono project manager. Vale solo se il progetto è fermo davvero: il lavoro della fase è finito e i documenti richiesti
// sono approvati (una fase a metà non è «ferma»), oppure il cancello è stato respinto. Note «to_ask» le distingue
// dalle approvazioni aperte; State è la fase.
func (s *Server) todoGateToAsk(ctx context.Context, tx pgx.Tx, memberID string) ([]todoItem, error) {
	gates, err := todo.StalledGates(ctx, tx, memberID)
	if err != nil {
		return nil, err
	}
	out := make([]todoItem, len(gates))
	for i, g := range gates {
		out[i] = g.Item
	}
	if s.proj == nil || s.proj.DocsGate == nil {
		return out, nil
	}
	ready := []todoItem{}
	for i, it := range out {
		missing, _, err := s.proj.DocsGate(ctx, tx, gates[i].ProjectID, it.ID)
		if err != nil {
			return nil, err
		}
		if len(missing) == 0 {
			ready = append(ready, it)
		}
	}
	return ready, nil
}

// todoReleaseSummary: per chi gestisce i rilasci, quanti sono pianificati e quanti hanno la data prevista passata.
func (s *Server) todoReleaseSummary(ctx context.Context, tx pgx.Tx, actor engine.Actor) (*todoReleases, error) {
	if !actor.Has(rbac.ReleaseManage) {
		return nil, nil
	}
	planned, late, err := todo.PlannedReleaseCounts(ctx, tx)
	if err != nil || planned == 0 {
		return nil, err
	}
	return &todoReleases{Planned: planned, Late: late}, nil
}

// todoToDecide: le cose da decidere del DevSecOps, per chi gestisce i rilasci o il DevSecOps. Senza niente da
// decidere la riga non compare.
func (s *Server) todoToDecide(ctx context.Context, tx pgx.Tx, actor engine.Actor) (*todoDecide, error) {
	if s.dso == nil || !(actor.Has(rbac.ReleaseManage) || actor.Has(rbac.DevsecopsAdmin)) {
		return nil, nil
	}
	list, err := s.dso.DecisionsOf(ctx, tx, actor, devsecops.MatrixFilter{})
	if err != nil {
		if errors.Is(err, engine.ErrForbidden) {
			return nil, nil
		}
		return nil, err
	}
	if len(list.Items) == 0 {
		return nil, nil
	}
	top := list.Items
	if len(top) > 3 {
		top = top[:3]
	}
	return &todoDecide{Count: len(list.Items), Products: list.Products, Top: top}, nil
}
