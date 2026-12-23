package portfolio

import (
	"context"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/portfolio/internal/portfoliosql"
	"regia/internal/platform/audit"
	"regia/internal/platform/rbac"
	"regia/internal/platform/sqlval"
)

// MoveInput forza la posizione di una richiesta (1 = prima); nil torna all'ordine automatico.
type MoveInput struct {
	Position *int   `json:"position"`
	Reason   string `json:"reason"`
}

// Move forza a mano la posizione di una richiesta in graduatoria, con motivazione
// obbligatoria, voce nella storia e audit. Se gli obblighi normativi stanno in testa,
// la richiesta si sposta solo dentro il proprio gruppo. La posizione si conta nella lista ristretta da f, quella che
// legge chi sposta; la graduatoria restituita e le posizioni nella storia sono quelle complete.
func (s *Service) Move(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, f RankFilter, in MoveInput) (*Ranking, error) {
	el, err := s.loadRequest(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	st, err := GetSettings(ctx, tx)
	if err != nil {
		return nil, err
	}
	allowed := actor.Has(rbac.PortfolioAdmin)
	if !allowed && len(st.RankRoles) > 0 {
		if allowed, err = engine.HasRole(ctx, tx, el.ID, actor.MemberID, st.RankRoles); err != nil {
			return nil, err
		}
	}
	if !allowed {
		return nil, engine.ErrForbidden
	}
	in.Reason = strings.TrimSpace(in.Reason)
	if in.Reason == "" {
		return nil, engine.Required("reason", "serve una motivazione per cambiare l'ordine della graduatoria")
	}
	if len(in.Reason) > 1000 {
		return nil, engine.TooLong("reason", 1000, "motivazione troppo lunga (massimo 1000 caratteri)")
	}
	before, err := s.Ranking(ctx, tx, actor, nil)
	if err != nil {
		return nil, err
	}
	idx := slices.IndexFunc(before.Items, func(it *Item) bool { return it.ID == el.ID })
	if idx < 0 {
		// I parametri del messaggio sono la mappa che chiede engine.InvalidParams: le chiavi servono ai cataloghi i18n.
		return nil, engine.InvalidParams("validation.portfolio.not_ranked", "position", map[string]any{"stage": el.State}, "la richiesta non è in graduatoria (fase %s)", el.State)
	}
	cur := before.Items[idx]
	if in.Position == nil && !cur.Pinned {
		return before, nil
	}
	var pins map[string]int
	if in.Position != nil {
		if pins, err = s.pinsFor(ctx, tx, actor, st, before, cur, f, *in.Position); err != nil {
			return nil, err
		}
	}
	if err := saveRanks(ctx, tx, actor, before.Items, cur, pins, in.Reason); err != nil {
		return nil, err
	}
	after, err := s.Ranking(ctx, tx, actor, nil)
	if err != nil {
		return nil, err
	}
	to := 0
	for _, it := range after.Items {
		if it.ID == el.ID {
			to = it.Position
		}
	}
	if err := recordRank(ctx, tx, actor, el.ID, cur.Position, to, in.Position != nil, in.Reason); err != nil {
		return nil, err
	}
	return after, nil
}

// pinsFor calcola le posizioni forzate da salvare per mettere cur nella posizione p della lista ristretta da f.
func (s *Service) pinsFor(ctx context.Context, tx pgx.Tx, actor engine.Actor, st Settings, full *Ranking, cur *Item, f RankFilter, p int) (map[string]int, error) {
	seen := full
	if f.restricted() {
		var err error
		if seen, err = s.RankingFor(ctx, tx, actor, nil, f); err != nil {
			return nil, err
		}
	}
	target, err := targetOf(p, st, seen, cur)
	if err != nil {
		return nil, err
	}
	return pinsAfterMove(st, full, cur, target), nil
}

// targetOf restituisce la richiesta che occupa la posizione scelta nella lista che legge chi sposta. Con gli obblighi
// normativi in testa la posizione deve stare nel gruppo della richiesta spostata.
func targetOf(p int, st Settings, seen *Ranking, cur *Item) (*Item, error) {
	if !slices.ContainsFunc(seen.Items, func(it *Item) bool { return it.ID == cur.ID }) {
		return nil, engine.InvalidCode("validation.portfolio.not_in_scope", "position", "la richiesta non è nell'area e nel periodo scelti")
	}
	if p < 1 || p > len(seen.Items) {
		return nil, engine.OutOfRange("position", 1, len(seen.Items), "posizione fuori dalla graduatoria (1-%d)", len(seen.Items))
	}
	if st.MandatoryFirst {
		m := seen.Mandatory
		switch {
		case cur.IsMandatory && p > m:
			return nil, engine.InvalidParams("validation.portfolio.position_mandatory_top", "position", map[string]any{"max": m}, "gli obblighi normativi restano in testa: posizione tra 1 e %d", m)
		case !cur.IsMandatory && p <= m:
			return nil, engine.InvalidParams("validation.portfolio.position_first_available", "position", map[string]any{"first": m + 1}, "gli obblighi normativi restano in testa: la prima posizione disponibile è %d", m+1)
		}
	}
	return seen.Items[p-1], nil
}

// pinsAfterMove mette cur al posto di target nella graduatoria completa (subito prima se sale, subito dopo se scende)
// e restituisce le posizioni forzate del suo gruppo che servono a ottenere quell'ordine. Le altre richieste già
// forzate seguono la loro riga: ferme al numero di prima, scavalcherebbero le vicine.
func pinsAfterMove(st Settings, full *Ranking, cur, target *Item) map[string]int {
	var group []*Item
	for _, it := range full.Items {
		if !st.MandatoryFirst || it.IsMandatory == cur.IsMandatory {
			group = append(group, it)
		}
	}
	indexOf := func(id string) int { return slices.IndexFunc(group, func(it *Item) bool { return it.ID == id }) }
	from, to := indexOf(cur.ID), indexOf(target.ID)
	if to < 0 { // target è oltre rankLimit: il posto più vicino è l'ultimo
		to = len(group) - 1
	}
	group = slices.Insert(slices.Delete(group, from, from+1), to, cur)
	pins := map[string]int{}
	for i, it := range group {
		if it.Pinned || it.ID == cur.ID {
			pins[it.ID] = i + 1
		}
	}
	return pins
}

// saveRanks salva la posizione di cur con la motivazione (nessuna posizione = ordine automatico) e aggiorna solo il
// numero alle altre richieste forzate: motivazione, autore e data restano quelli di chi le ha spostate.
func saveRanks(ctx context.Context, tx pgx.Tx, actor engine.Actor, items []*Item, cur *Item, pins map[string]int, reason string) error {
	// Le posizioni vanno da 1 al numero di richieste in graduatoria (al massimo rankLimit): la conversione a 32 bit
	// non può girare.
	set := portfoliosql.SetRankParams{ElementID: cur.ID, Reason: reason, SetBy: sqlval.OptionalString(actor.MemberID)}
	if p, ok := pins[cur.ID]; ok {
		r := int32(p)
		set.Rank = &r
	}
	q := portfoliosql.New(tx)
	if err := q.SetRank(ctx, set); err != nil {
		return err
	}
	var shifted portfoliosql.ShiftRanksParams
	for _, it := range items {
		if p, ok := pins[it.ID]; ok && it.ID != cur.ID && p != it.pin {
			shifted.ElementIds = append(shifted.ElementIds, it.ID)
			shifted.Ranks = append(shifted.Ranks, int32(p))
		}
	}
	if len(shifted.ElementIds) == 0 {
		return nil
	}
	return q.ShiftRanks(ctx, shifted)
}

// recordRank scrive la voce nella storia della richiesta e quella nel registro.
func recordRank(ctx context.Context, tx pgx.Tx, actor engine.Actor, elementID string, from, to int, manual bool, reason string) error {
	field := "pinned"
	if !manual {
		field = "automatic"
	}
	if err := engine.AddActivity(ctx, tx, elementID, actor.MemberID, "rank", field, rankAdded{Position: to, Reason: reason}, rankRemoved{Position: from}); err != nil {
		return err
	}
	ev := audit.Event{Action: "portfolio.rank", EntityType: "business_request", EntityID: elementID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}
	return audit.AppendPayload(ctx, tx, ev, rankPayload{From: from, To: to, Manual: manual, ReasonLength: len(reason)})
}
