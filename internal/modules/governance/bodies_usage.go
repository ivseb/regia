package governance

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/governance/internal/govsql"
	"regia/internal/platform/rbac"
)

// «Dove interviene questo organo»: nel modulo dell'organo niente diceva in quali processi
// entra. Qui si elencano le regole di «Chi approva» che lo nominano, per organo preciso o per tipo (se è l'unico
// organo attivo di quel tipo), con la fase in cui decide.

// BodyUse è una regola di approvazione in cui l'organo decide.
type BodyUse struct {
	PolicyID string `json:"policy_id"`
	Name     string `json:"name"`
	Type     string `json:"type"`  // tipo di elemento, vuoto = tutti
	Stage    string `json:"stage"` // fase in cui si applica
	// Area: dove si applica la regola (documenti controllati, cancelli di fase, deroghe…), come in «Chi approva».
	Area   string `json:"area"`
	ByKind bool   `json:"by_kind"`
	// Ambiguous: la regola nomina il tipo e di quel tipo ci sono più organi attivi: decide il primo in ordine di nome.
	Ambiguous bool `json:"ambiguous"`
}

// BodyUsage dice dove interviene un organo; Meetings e OpenSteps danno la misura di quanto lavoro porta.
type BodyUsage struct {
	Policies  []BodyUse `json:"policies"`
	OpenSteps int       `json:"open_steps"` // richieste in attesa dell'organo
}

// Usage elenca le regole che nominano l'organo.
func (s *Service) Usage(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) (*BodyUsage, error) {
	if !actor.Has(rbac.ElementRead) {
		return nil, engine.ErrForbidden
	}
	if !engine.IsUUID(id) {
		return nil, engine.ErrNotFound
	}
	q := govsql.New(tx)
	body, err := q.BodyKindCount(ctx, id)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, engine.ErrNotFound
		}
		return nil, err
	}
	out := &BodyUsage{Policies: []BodyUse{}}
	rows, err := q.BodyPolicies(ctx, govsql.BodyPoliciesParams{BodyID: id, Kind: body.Kind})
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		out.Policies = append(out.Policies, BodyUse{PolicyID: r.PolicyID, Name: r.Name, Type: r.TypeName, Stage: r.Stage,
			Area: approval.AreaOf(r.Stage, r.TypeKey), ByKind: r.ByKind, Ambiguous: r.ByKind && body.SameKind > 1})
	}
	steps, err := q.BodyOpenSteps(ctx, &id)
	out.OpenSteps = int(steps)
	return out, err
}
