package facts

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/config"
	"regia/internal/engine/core"
	"regia/internal/engine/notify"
)

// GateItems registra chi sa dire cosa blocca un cancello.
func (s *Service) GateItems(fn core.GateItemsFunc) { s.Hooks.GateItems = append(s.Hooks.GateItems, fn) }

// gateItems raccoglie le voci dei moduli per un cancello non superato.
func (s *Service) gateItems(ctx context.Context, tx pgx.Tx, el *core.Element, g core.Gate) ([]core.GateItem, error) {
	var out []core.GateItem
	for _, fn := range s.Hooks.GateItems {
		items, err := fn(ctx, tx, el, g)
		if err != nil {
			return nil, err
		}
		out = append(out, items...)
	}
	return out, nil
}

// NotifyGateOverride avvisa chi doveva sbloccare i cancelli scavalcati d'ufficio.
func NotifyGateOverride(ctx context.Context, tx pgx.Tx, actor core.Actor, elementID string, gates []GateResult, reason string) error {
	seen := map[string]bool{actor.MemberID: true}
	var members []string
	for _, g := range gates {
		for _, it := range g.Items {
			for _, m := range it.Members {
				if !seen[m] && config.IsUUID(m) {
					seen[m] = true
					members = append(members, m)
				}
			}
		}
	}
	if len(members) == 0 {
		return nil
	}
	_, err := notify.Emit(ctx, tx, notify.Notice{Kind: notify.KindByAdmin, ElementID: elementID, ActorID: actor.MemberID,
		Members: members, Payload: map[string]any{"event": "gate_override", "reason": reason}})
	return err
}
