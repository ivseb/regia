package configuration

import (
	"context"
	"encoding/json"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/grc"
)

// decisionsPayload è l'elenco proposto delle decisioni di applicabilità.
type decisionsPayload struct {
	Items []grc.Decision `json:"items"`
}

// registerSensitiveApplicability registra le decisioni di applicabilità di norme e controlli.
func (s *Server) registerSensitiveApplicability() {
	s.FourEyes.Register(engine.Sensitive{
		Kind: VReqApplicability, Area: areaGRC, Perms: []string{grc.PermAdmin}, Default: true,
		Title: sensitiveNameOf(grc.RequirementLabel),
		Current: func(ctx context.Context, tx pgx.Tx, key string) (any, error) {
			return grc.RequirementDecisions(ctx, tx, key)
		},
		Changes: func(ctx context.Context, tx pgx.Tx, _ engine.Actor, key string, raw json.RawMessage) ([]engine.SensitiveChange, error) {
			cur, err := grc.RequirementDecisions(ctx, tx, key)
			if err != nil {
				return nil, err
			}
			return decisionChanges(ctx, tx, cur, raw)
		},
		Rebase: func(ctx context.Context, tx pgx.Tx, key string, pending, proposed json.RawMessage) (json.RawMessage, error) {
			cur, err := grc.RequirementDecisions(ctx, tx, key)
			if err != nil {
				return nil, err
			}
			return rebaseDecisions(cur, pending, proposed)
		},
		Apply: func(ctx context.Context, tx pgx.Tx, a engine.Actor, key string, raw json.RawMessage) (any, error) {
			in, err := decodeRaw[decisionsPayload](raw)
			if err != nil {
				return nil, err
			}
			if err := s.GRC.SetRequirementApplicability(ctx, tx, a, key, in.Items); err != nil {
				return nil, err
			}
			return s.GRC.Requirement(ctx, tx, a, key)
		},
	})
	s.FourEyes.Register(engine.Sensitive{
		Kind: VCtrlApplicability, Area: areaGRC, Perms: []string{grc.PermAdmin}, Default: true,
		Title: sensitiveNameOf(grc.ControlTitle),
		Current: func(ctx context.Context, tx pgx.Tx, key string) (any, error) {
			return grc.ControlDecisions(ctx, tx, key)
		},
		Changes: func(ctx context.Context, tx pgx.Tx, _ engine.Actor, key string, raw json.RawMessage) ([]engine.SensitiveChange, error) {
			cur, err := grc.ControlDecisions(ctx, tx, key)
			if err != nil {
				return nil, err
			}
			return decisionChanges(ctx, tx, cur, raw)
		},
		Rebase: func(ctx context.Context, tx pgx.Tx, key string, pending, proposed json.RawMessage) (json.RawMessage, error) {
			cur, err := grc.ControlDecisions(ctx, tx, key)
			if err != nil {
				return nil, err
			}
			return rebaseDecisions(cur, pending, proposed)
		},
		Apply: func(ctx context.Context, tx pgx.Tx, a engine.Actor, key string, raw json.RawMessage) (any, error) {
			in, err := decodeRaw[decisionsPayload](raw)
			if err != nil {
				return nil, err
			}
			return s.GRC.SetControlScopes(ctx, tx, a, key, in.Items)
		},
	})

}

// «Cosa cambia» delle decisioni: solo le righe diverse da quelle in vigore, con il nome e la
// chiave del perimetro e la motivazione (prima l'approvatore leggeva l'id).
func decisionChanges(ctx context.Context, tx pgx.Tx, current json.RawMessage, raw json.RawMessage) ([]engine.SensitiveChange, error) {
	in, err := decodeRaw[decisionsPayload](raw)
	if err != nil {
		return nil, err
	}
	var cur []grc.Decision
	_ = json.Unmarshal(current, &cur)
	out := []engine.SensitiveChange{{Code: "decisions_replaced", Params: map[string]any{"before": len(cur), "after": len(in.Items)}}}
	was := map[string]grc.Decision{}
	for _, d := range cur {
		was[decisionKey(d)] = d
	}
	now := map[string]bool{}
	for _, d := range in.Items {
		now[decisionKey(d)] = true
		if old, ok := was[decisionKey(d)]; ok && old.Status == d.Status && old.Justification == d.Justification {
			continue
		}
		ref, name := grc.ScopeName(ctx, tx, d.Scope, d.Target)
		out = append(out, engine.SensitiveChange{Code: "decision", Params: map[string]any{"scope": d.Scope, "target": d.Target,
			"ref": ref, "name": name, "status": d.Status, "justification": d.Justification}})
	}
	for _, d := range cur {
		if now[decisionKey(d)] {
			continue
		}
		ref, name := grc.ScopeName(ctx, tx, d.Scope, d.Target)
		out = append(out, engine.SensitiveChange{Code: "decision_removed", Params: map[string]any{"scope": d.Scope, "target": d.Target,
			"ref": ref, "name": name, "status": d.Status}})
	}
	return out, nil
}

// decisionKey identifica il perimetro di una decisione (tutta l'organizzazione non ha target).
func decisionKey(d grc.Decision) string { return d.Scope + ":" + d.Target }

// rebaseDecisions porta sulla proposta in attesa la modifica di quella nuova: le righe che la nuova
// cambia rispetto alla configurazione in vigore (aggiunte, cambiate o tolte) si applicano al
// contenuto in attesa. Se la nuova parte già dal contenuto in attesa il risultato non cambia.
func rebaseDecisions(current, pending, proposed json.RawMessage) (json.RawMessage, error) {
	var cur []grc.Decision
	_ = json.Unmarshal(current, &cur)
	pend, err := decodeRaw[struct {
		Items []grc.Decision `json:"items"`
	}](pending)
	if err != nil {
		return nil, err
	}
	in, err := decodeRaw[struct {
		Items []grc.Decision `json:"items"`
	}](proposed)
	if err != nil {
		return nil, err
	}
	was := map[string]grc.Decision{}
	for _, d := range cur {
		was[decisionKey(d)] = d
	}
	set, drop := map[string]grc.Decision{}, map[string]bool{}
	inNew := map[string]bool{}
	for _, d := range in.Items {
		k := decisionKey(d)
		inNew[k] = true
		if old, ok := was[k]; !ok || old.Status != d.Status || old.Justification != d.Justification {
			set[k] = d
		}
	}
	for _, d := range cur {
		if !inNew[decisionKey(d)] {
			drop[decisionKey(d)] = true
		}
	}
	out := []grc.Decision{}
	seen := map[string]bool{}
	for _, d := range pend.Items {
		k := decisionKey(d)
		if drop[k] || seen[k] {
			continue
		}
		seen[k] = true
		if n, ok := set[k]; ok {
			d = n
		}
		out = append(out, d)
	}
	for _, d := range in.Items {
		k := decisionKey(d)
		if _, ok := set[k]; ok && !seen[k] {
			seen[k] = true
			out = append(out, d)
		}
	}
	return json.Marshal(itemsOut[grc.Decision]{Items: out})
}
