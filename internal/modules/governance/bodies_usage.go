package governance

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/platform/rbac"
)

// «Dove interviene questo organo» (verifica di usabilità, A9): nel modulo dell'organo niente diceva in quali processi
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
	var kind string
	var n int
	if err := tx.QueryRow(ctx, `select b.kind, (select count(*)::int from governance_bodies x where x.kind = b.kind and not x.archived)
		from governance_bodies b where b.id = $1`, id).Scan(&kind, &n); err != nil {
		if err == pgx.ErrNoRows {
			return nil, engine.ErrNotFound
		}
		return nil, err
	}
	out := &BodyUsage{Policies: []BodyUse{}}
	rows, err := tx.Query(ctx, `select p.id::text, p.name, coalesce(t.name, ''), p.stage, coalesce(t.key, ''),
			not jsonb_path_exists(p.rules, '$.rules[*].steps[*].approvers[*] ? (@.body == $v)', jsonb_build_object('v', $1::text))
		from approval_policies p left join element_types t on t.tenant_id = p.tenant_id and t.id = p.type_id
		where p.active and (
			jsonb_path_exists(p.rules, '$.rules[*].steps[*].approvers[*] ? (@.body == $v)', jsonb_build_object('v', $1::text))
			or jsonb_path_exists(p.rules, '$.rules[*].steps[*].approvers[*] ? (@.body == $k)', jsonb_build_object('k', $2::text)))
		order by coalesce(t.name, ''), p.stage, p.name`, id, kind)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var u BodyUse
		var typeKey string
		if err := rows.Scan(&u.PolicyID, &u.Name, &u.Type, &u.Stage, &typeKey, &u.ByKind); err != nil {
			rows.Close()
			return nil, err
		}
		u.Area = approval.AreaOf(u.Stage, typeKey)
		u.Ambiguous = u.ByKind && n > 1
		out.Policies = append(out.Policies, u)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	err = tx.QueryRow(ctx, `select count(distinct coalesce(rq.element_id, rq.id))::int from approval_step_assignees a
		join approval_steps st on st.tenant_id = a.tenant_id and st.id = a.step_id and st.decision = 'pending'
		join approval_requests rq on rq.tenant_id = st.tenant_id and rq.id = st.request_id and rq.status = 'pending'
		where a.body_id = $1`, id).Scan(&out.OpenSteps)
	return out, err
}
