package architecture

import (
	"context"
	"slices"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/architecture/internal/archsql"
	"regia/internal/platform/audit"
)

// L'ordine di priorità delle aree toccate.
//
// Le aree toccate fanno da deliverable della richiesta: chi la analizza dice in che ordine contano per il business.
// L'ordine sta su ext_impact.priority_order; la posizione che si mostra (1, 2, 3…) la calcola impact_priority, che
// salta le aree annullate. Dal legame impact_id la leggono le parti del progetto che nascono dalle aree
// (modules/projects): la priorità non si copia.
//
// Lo dà chi può aggiungere un'area toccata (canAnalyse), e come le aree è fermo quando il contenuto della richiesta è
// fermo (engine/frozen_content.go); chi amministra l'organizzazione passa d'ufficio.

// lockRequestAreas mette in fila chi scrive l'ordine delle aree della stessa richiesta: due aree non hanno lo stesso posto.
func lockRequestAreas(ctx context.Context, tx pgx.Tx, requestID string) error {
	return archsql.New(tx).LockRequestAreas(ctx, requestID)
}

// nextPriority: il posto di un'area che nasce adesso. Se la richiesta ha già un ordine è l'ultimo; altrimenti nessuno.
func nextPriority(ctx context.Context, tx pgx.Tx, requestID string) (*int, error) {
	if err := lockRequestAreas(ctx, tx, requestID); err != nil {
		return nil, err
	}
	next, err := archsql.New(tx).NextPriority(ctx, requestID)
	if err != nil || next == nil {
		return nil, err
	}
	n := int(*next)
	return &n, nil
}

// reorderPayload è il contenuto della traccia di un nuovo ordine delle aree.
type reorderPayload struct {
	Request string   `json:"request"`
	Order   []string `json:"order"`
}

// ReorderImpacts scrive l'ordine di priorità delle aree toccate della richiesta: ids sono le aree nell'ordine voluto.
// Le aree non annullate che mancano dall'elenco (nate nel frattempo) restano in coda, nell'ordine che avevano; quelle
// annullate non hanno un posto. Restituisce l'analisi aggiornata.
func (s *Service) ReorderImpacts(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, ids []string) (*Analysis, error) {
	req, err := s.request(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	if ok, err := s.canAnalyse(ctx, tx, actor, req); err != nil || !ok {
		return nil, firstErr(err, engine.ErrForbidden)
	}
	// L'ordine è parte del perimetro: quando il contenuto della richiesta è fermo non si cambia (come le aree).
	if err := s.eng.CheckContent(ctx, tx, actor, req); err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		return nil, engine.Required("ids", "indica le aree toccate nell'ordine voluto")
	}
	if err := lockRequestAreas(ctx, tx, req.ID); err != nil {
		return nil, err
	}
	q := archsql.New(tx)
	current, err := q.ImpactAreasInOrder(ctx, req.ID)
	if err != nil {
		return nil, err
	}
	order, names, before, err := wantedOrder(current, ids)
	if err != nil {
		return nil, err
	}
	if !slices.Equal(order, before) {
		if err := writeOrder(ctx, tx, actor, req, order, names); err != nil {
			return nil, err
		}
	}
	return s.Analysis(ctx, tx, actor, req.ID)
}

// wantedOrder combina l'ordine richiesto con le aree esistenti: restituisce id e titoli nel nuovo ordine
// e l'ordine in vigore (solo le aree che hanno un posto).
func wantedOrder(current []archsql.ImpactAreasInOrderRow, ids []string) (order, names, before []string, err error) {
	byID := map[string]archsql.ImpactAreasInOrderRow{}
	before = []string{}
	for _, a := range current {
		byID[a.ElementID] = a
		if a.Placed {
			before = append(before, a.ElementID)
		}
	}
	order, names = []string{}, []string{}
	place := func(a archsql.ImpactAreasInOrderRow) {
		if a.Cancelled || slices.Contains(order, a.ElementID) {
			return
		}
		order, names = append(order, a.ElementID), append(names, a.Title)
	}
	seen := map[string]bool{}
	for _, id := range ids {
		a, ok := byID[id]
		if !ok {
			return nil, nil, nil, engine.InvalidParams("validation.architecture.depends_on_unknown", "ids", map[string]any{"ref": id}, "%q non è un impatto di questa richiesta", id)
		}
		if seen[id] {
			return nil, nil, nil, engine.InvalidCode("validation.duplicate", "ids", "la stessa area toccata compare due volte nell'ordine")
		}
		seen[id] = true
		place(a)
	}
	for _, a := range current {
		place(a)
	}
	return order, names, before, nil
}

// writeOrder scrive il nuovo ordine di priorità con la sua attività e la traccia.
func writeOrder(ctx context.Context, tx pgx.Tx, actor engine.Actor, req *engine.Element, order, names []string) error {
	q := archsql.New(tx)
	if err := q.ClearPriorityOrder(ctx, req.ID); err != nil {
		return err
	}
	if err := q.SetPriorityOrder(ctx, archsql.SetPriorityOrderParams{RequestID: req.ID, Ids: order}); err != nil {
		return err
	}
	payload := reorderPayload{Request: req.Key, Order: names}
	if err := engine.AddActivity(ctx, tx, req.ID, actor.MemberID, "impact", "reordered", struct {
		Order []string `json:"order"`
	}{names}, nil); err != nil {
		return err
	}
	return audit.AppendPayload(ctx, tx, audit.Event{Action: "impact.reorder", EntityType: RequestType, EntityID: req.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, payload)
}
