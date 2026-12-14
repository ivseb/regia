package architecture

import (
	"context"
	"slices"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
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
// fermo (engine/contenuto_fermo.go); chi amministra l'organizzazione passa d'ufficio.

// lockRequestAreas mette in fila chi scrive l'ordine delle aree della stessa richiesta: due aree non hanno lo stesso posto.
func lockRequestAreas(ctx context.Context, tx pgx.Tx, requestID string) error {
	_, err := tx.Exec(ctx, "select 1 from elements where id = $1 for update", requestID)
	return err
}

// nextPriority: il posto di un'area che nasce adesso. Se la richiesta ha già un ordine è l'ultimo; altrimenti nessuno.
func nextPriority(ctx context.Context, tx pgx.Tx, requestID string) (*int, error) {
	if err := lockRequestAreas(ctx, tx, requestID); err != nil {
		return nil, err
	}
	var next *int
	err := tx.QueryRow(ctx, "select max(priority_order) + 1 from ext_impact where request_id = $1", requestID).Scan(&next)
	return next, err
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
	type area struct {
		id, app   string
		cancelled bool
		placed    bool
	}
	rows, err := tx.Query(ctx, `select x.element_id::text, ap.title, coalesce(o.category, '') = 'cancelled' or x.change_kind in ('none','verify','pending'), impact_priority(x.element_id) is not null
		from ext_impact x
		join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id and e.deleted_at is null
		join elements ap on ap.tenant_id = x.tenant_id and ap.id = x.application_id
		left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
		where x.request_id = $1 order by impact_priority(x.element_id) nulls last, e.number`, req.ID)
	if err != nil {
		return nil, err
	}
	current, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (area, error) {
		var a area
		err := r.Scan(&a.id, &a.app, &a.cancelled, &a.placed)
		return a, err
	})
	if err != nil {
		return nil, err
	}
	byID := map[string]area{}
	before := []string{} // l'ordine in vigore: solo le aree che hanno un posto
	for _, a := range current {
		byID[a.id] = a
		if a.placed {
			before = append(before, a.id)
		}
	}
	order, names := []string{}, []string{}
	place := func(a area) {
		if a.cancelled || slices.Contains(order, a.id) {
			return
		}
		order, names = append(order, a.id), append(names, a.app)
	}
	seen := map[string]bool{}
	for _, id := range ids {
		a, ok := byID[id]
		if !ok {
			return nil, engine.InvalidParams("validation.architecture.depends_on_unknown", "ids", map[string]any{"ref": id}, "%q non è un impatto di questa richiesta", id)
		}
		if seen[id] {
			return nil, engine.InvalidCode("validation.duplicate", "ids", "la stessa area toccata compare due volte nell'ordine")
		}
		seen[id] = true
		place(a)
	}
	for _, a := range current {
		place(a)
	}
	if !slices.Equal(order, before) {
		if _, err := tx.Exec(ctx, "update ext_impact set priority_order = null where request_id = $1 and priority_order is not null", req.ID); err != nil {
			return nil, err
		}
		if _, err := tx.Exec(ctx, `update ext_impact x set priority_order = o.ord
			from unnest($2::uuid[]) with ordinality o(id, ord) where x.request_id = $1 and x.element_id = o.id`, req.ID, order); err != nil {
			return nil, err
		}
		if err := engine.AddActivity(ctx, tx, req.ID, actor.MemberID, "impact", "reordered", map[string]any{"order": names}, nil); err != nil {
			return nil, err
		}
		if err := audit.Append(ctx, tx, audit.Event{Action: "impact.reorder", EntityType: RequestType, EntityID: req.ID,
			ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP,
			Payload: map[string]any{"request": req.Key, "order": names}}); err != nil {
			return nil, err
		}
	}
	return s.Analysis(ctx, tx, actor, req.ID)
}
