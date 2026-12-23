package lifecycle

import (
	"context"
	"slices"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/config"
	"regia/internal/engine/core"
	"regia/internal/engine/fields"
)

// Svuotare un dato di un modulo (una stima, un numero): prima un campo cancellato restava com'era, senza
// dirlo, perché il server leggeva «vuoto» come «non cambiare». I moduli ora ricevono per nome i dati da
// svuotare (clear) e, prima di farlo, chiedono qui se ha senso.
//
// Non ha senso quando il processo dell'elemento chiede quel dato per una fase che l'elemento ha già
// raggiunto: un gate che blocca, la cui condizione cita il fatto («estimate_max: presente»), sta su un
// passaggio verso una fase del percorso principale in cui l'elemento è già o che ha già superato. In quel
// caso la modifica è rifiutata con il motivo e il rimedio (validation.needed_by_phase): il dato si può
// cambiare, non togliere; per toglierlo si riporta l'elemento prima di quella fase con «Correggi la fase».
// Chi amministra l'organizzazione lo svuota lo stesso, d'ufficio: la storia lo segna (ufficio.go).

// ClearNeed dice perché un dato non si può svuotare: l'elemento è in Phase e il dato serve da Since in poi
// (lo chiede il controllo Gate); per toglierlo si riporta l'elemento in Until ("" se serve fin dalla prima fase).
type ClearNeed struct {
	Key   string `json:"key"`
	Name  string `json:"name"`
	Phase string `json:"phase"`
	Since string `json:"since"`
	Until string `json:"until"`
	Gate  string `json:"gate"`
	// ByAdmin: chi guarda amministra l'organizzazione e lo svuota lo stesso, d'ufficio.
	ByAdmin bool `json:"by_admin,omitempty"`
}

// ClearNeedOf cerca il primo controllo del processo che chiede uno dei fatti indicati per una fase che
// l'elemento ha già raggiunto. nil = il dato si può svuotare.
func (s *Service) ClearNeedOf(ctx context.Context, tx pgx.Tx, el *core.Element, key, name string, facts ...string) (*ClearNeed, error) {
	if el == nil || el.StateID == nil || len(facts) == 0 {
		return nil, nil
	}
	fl, err := s.FlowOf(ctx, tx, el)
	if err != nil || fl.W == nil {
		return nil, err
	}
	p, err := s.LockPosition(ctx, tx, el)
	if err != nil || p.Pos < 0 {
		return nil, err
	}
	gates := map[string]core.Gate{}
	for _, g := range fl.W.Gates {
		gates[g.Key] = g
	}
	first := -1 // la prima fase del percorso che chiede il dato, tra quelle già raggiunte
	var by core.Gate
	for _, tr := range fl.W.Transitions {
		to := fields.MainPathIndex(fl.States, tr.To)
		if to < 0 || to > p.Pos || (first >= 0 && to >= first) {
			continue
		}
		if g, ok := gateNeeding(tr, gates, facts); ok {
			first, by = to, g
		}
	}
	if first < 0 {
		return nil, nil
	}
	n := &ClearNeed{Key: key, Name: name, Phase: p.Phase, Since: mainPathName(fl.States, first), Until: mainPathName(fl.States, first-1), Gate: by.Name}
	if n.Gate == "" {
		n.Gate = by.Key
	}
	return n, nil
}

// gateNeeding dà il primo cancello del passaggio, bloccante e con condizione, che cita uno dei fatti indicati.
func gateNeeding(tr core.Transition, gates map[string]core.Gate, facts []string) (core.Gate, bool) {
	for _, k := range tr.Gates {
		g, ok := gates[k]
		if !ok || g.Warn || g.Condition == "" {
			continue
		}
		c, err := core.ParseCondition(g.Condition)
		if err != nil {
			continue
		}
		if slices.ContainsFunc(c.Keys(), func(f string) bool { return slices.Contains(facts, f) }) {
			return g, true
		}
	}
	return core.Gate{}, false
}

// CheckClear rifiuta lo svuotamento del dato «key» (nome «name») se uno dei fatti indicati serve a una
// fase già raggiunta. Senza processo, o se nessun gate cita quei fatti, non rifiuta nulla.
func (s *Service) CheckClear(ctx context.Context, tx pgx.Tx, actor core.Actor, el *core.Element, key, name string, facts ...string) error {
	n, err := s.ClearNeedOf(ctx, tx, el, key, name, facts...)
	if err != nil || n == nil {
		return err
	}
	if config.ActsAsAdmin(actor) {
		return config.RecordByAdmin(ctx, tx, actor, config.ByAdmin{Action: "field.locked." + key, ElementID: el.ID, NeedReason: true,
			Extra: map[string]any{"key": key, "name": name, "phase": n.Phase, "until": n.Until, "cleared": true}})
	}
	if n.Until == "" {
		return core.InvalidParams("validation.needed_always", key, map[string]any{"field": name, "since": n.Since, "gate": n.Gate, "key": el.Key},
			"«%s» non si può svuotare: %s lo chiede fin da «%s» (%s). Puoi cambiarlo, non toglierlo", name, el.Key, n.Since, n.Gate)
	}
	return core.InvalidParams("validation.needed_by_phase", key,
		map[string]any{"field": name, "phase": n.Phase, "since": n.Since, "until": n.Until, "gate": n.Gate, "key": el.Key, "remedy": "correct_phase"},
		"«%s» non si può svuotare: %s è in «%s» e il dato serve da «%s» in poi (%s). Puoi cambiarlo; per toglierlo riporta %s in «%s» con «Correggi la fase»",
		name, el.Key, n.Phase, n.Since, n.Gate, el.Key, n.Until)
}

// mainPathName è il nome della fase del percorso principale alla posizione indicata ("" se non c'è).
func mainPathName(states []core.State, pos int) string {
	i := 0
	for _, st := range states {
		if st.OffPath {
			continue
		}
		if i == pos {
			return st.Name
		}
		i++
	}
	return ""
}
