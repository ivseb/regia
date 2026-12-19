// Package handover è il passaggio di consegne prima della sospensione di una persona: elenca ciò che
// resterebbe senza responsabile (ruoli sugli elementi, controlli, passi di approvazione, organi, team, spazi,
// unità, team valutatori, deleghe della configurazione, sostituzioni) e passa a un'altra persona ciò che si
// può riassegnare con una scrittura diretta.
package handover

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
)

// Tipi di voce del passaggio di consegne.
const (
	KindRole       = "role"
	KindControl    = "control"
	KindApproval   = "approval"
	KindBody       = "body" // presidente, segretario o membro di un organo di governo (sedute e voti)
	KindTeam       = "team"
	KindSpace      = "space"
	KindUnit       = "unit"
	KindAssignment = "assignment" // incarico su un'unità (ruolo sul suo lavoro)
	KindConfig     = "config"
	KindDelegation = "delegation"
)

// Kinds: le voci nell'ordine in cui si mostrano.
var Kinds = []string{KindRole, KindControl, KindApproval, KindBody, KindTeam, KindSpace, KindUnit, KindAssignment, KindConfig, KindDelegation}

// Item è una cosa che resta alla persona.
type Item struct {
	Kind  string `json:"kind"`
	ID    string `json:"id"`    // elemento, passo, team, spazio, unità, delega...
	Key   string `json:"key"`   // chiave dell'elemento o dello spazio (per i link)
	Title string `json:"title"` // nome da mostrare
	// Ruolo sull'elemento (kind=role): chiave e nome, se è a titolare unico e quanti altri lo hanno.
	Role     string `json:"role,omitempty"`
	RoleName string `json:"role_name,omitempty"`
	Single   bool   `json:"single,omitempty"`
	Others   int    `json:"others,omitempty"`
	// Detail: tipo dell'elemento, passo dell'approvazione, area della delega, chi è sostituito; per gli organi
	// il ruolo (chair, secretary, member, member_nonvoting).
	Detail string `json:"detail,omitempty"`
}

// List è l'elenco completo delle consegne di una persona.
type List struct {
	Member string `json:"member"`
	Items  []Item `json:"items"`
}

// queries: una query per tipo; $1 è la persona. Colonne: id, key, title, detail.
var queries = map[string]string{
	KindControl: `select x.element_id::text, e.ref, e.title, ''
		from ext_control x join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id
		join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
		where x.owner_id = $1 and e.deleted_at is null order by sp.key, e.number`,
	// Passi in attesa di lei: per nome, o in un insieme o per ruolo (il Security del reparto) di cui è rimasta l'unica.
	KindApproval: `select st.id::text, coalesce(e.ref, ''), coalesce(e.title, nullif(rq.title, ''), rq.subject), st.ordinal::text
		from approval_steps st
		join approval_requests rq on rq.tenant_id = st.tenant_id and rq.id = st.request_id
		left join elements e on e.tenant_id = rq.tenant_id and e.id = rq.element_id
		left join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
		where st.decision = 'pending' and rq.status = 'pending'
		  and (st.approver_member_id = $1 or (st.approver_pool and not exists (
		    select 1 from approval_step_members sm where sm.tenant_id = st.tenant_id and sm.step_id = st.id and sm.member_id <> $1)
		    and exists (select 1 from approval_step_members sm where sm.tenant_id = st.tenant_id and sm.step_id = st.id and sm.member_id = $1))
		    or (st.approver_role_key is not null
		      and exists (select 1 from approval_step_assignees a where a.tenant_id = st.tenant_id and a.step_id = st.id and a.member_id = $1)
		      and not exists (select 1 from approval_step_assignees a where a.tenant_id = st.tenant_id and a.step_id = st.id
		        and (a.member_id <> $1 or a.group_id is not null))))
		order by rq.requested_at, st.ordinal`,
	// Presidente, segretario e membri degli organi (non archiviati): Key è il ruolo, Detail dice se il membro vota.
	KindBody: `select b.id::text, x.role, b.name, x.detail from governance_bodies b
		join lateral (
		  select 'chair' as role, '' as detail, 1 as ord where b.chair_id = $1
		  union all select 'secretary', '', 2 where b.secretary_id = $1
		  union all select 'member', case when m.voting then 'voting' else 'nonvoting' end, 3
		    from governance_body_members m where m.tenant_id = b.tenant_id and m.body_id = b.id and m.member_id = $1
		) x on true
		where not b.archived order by lower(b.name), x.ord`,
	KindTeam:  `select id::text, '', name, '' from org_units where kind = 'team' and manager_id = $1 and not archived order by lower(name)`,
	KindSpace: `select id::text, key, name, kind from spaces where lead_id = $1 and not archived order by lower(name)`,
	KindUnit:  `select id::text, coalesce(code, ''), name, kind from org_units where kind <> 'team' and manager_id = $1 and not archived order by lower(name)`,
	// Incarichi su un'unità dati di persona e ancora validi (non quelli che arrivano dall'IdP: li rifà la sincronizzazione).
	KindAssignment: `select ra.id::text, '', u.name, r.name from role_assignments ra
		join org_units u on u.tenant_id = ra.tenant_id and u.id = ra.unit_id
		join roles r on r.tenant_id = ra.tenant_id and r.id = ra.role_id
		where ra.member_id = $1 and ra.revoked_at is null and ra.origin <> 'idp' and assignment_active(ra.valid_from, ra.expires_at)
		order by lower(u.name), lower(r.name)`,
	KindConfig: `select id::text, key, case when kind = '' then '' else kind end, area
		from config_assignments where member_id = $1 order by area, kind, key`,
	// Sostituzioni in corso o future in cui fa da sostituto: chi la nomina resterebbe scoperto.
	KindDelegation: `select d.id::text, '', m.display_name, to_char(d.valid_to, 'YYYY-MM-DD')
		from delegations d join members m on m.tenant_id = d.tenant_id and m.id = d.from_member_id
		where d.to_member_id = $1 and d.valid_to > now() order by d.valid_from`,
}

// Load elenca ciò che resta alla persona: i ruoli sugli elementi aperti (non chiusi, non eliminati, non bozze)
// e, per ogni altro tipo, la query dedicata.
func Load(ctx context.Context, tx pgx.Tx, memberID string) (*List, error) {
	if !engine.IsUUID(memberID) {
		return nil, engine.ErrNotFound
	}
	h := &List{Items: []Item{}}
	if err := tx.QueryRow(ctx, `select display_name from members where id = $1`, memberID).Scan(&h.Member); err != nil {
		if err == pgx.ErrNoRows {
			return nil, engine.ErrNotFound
		}
		return nil, err
	}
	caps, err := engine.RoleCapsOf(ctx, tx)
	if err != nil {
		return nil, err
	}
	// Ruoli sugli elementi aperti (non chiusi, non eliminati, non bozze).
	rows, err := tx.Query(ctx, `select e.id::text, e.ref, e.title, et.name, r.key, r.name,
		(select count(*) from role_assignments x where x.tenant_id = s.tenant_id and x.element_id = s.element_id and x.role_id = s.role_id
		   and x.member_id is distinct from s.member_id)::int
		from role_assignments s
		join elements e on e.tenant_id = s.tenant_id and e.id = s.element_id
		join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
		join element_types et on et.tenant_id = e.tenant_id and et.id = e.type_id
		join roles r on r.tenant_id = s.tenant_id and r.id = s.role_id
		left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
		where s.member_id = $1 and e.deleted_at is null and not e.is_draft and coalesce(o.category, '') not in ('done', 'cancelled')
		  and not (r.key = 'control_owner' and exists (select 1 from ext_control x where x.element_id = e.id and x.owner_id = $1))
		order by et.name, sp.key, e.number, r.name`, memberID)
	if err != nil {
		return nil, err
	}
	var it Item
	if _, err := pgx.ForEachRow(rows, []any{&it.ID, &it.Key, &it.Title, &it.Detail, &it.Role, &it.RoleName, &it.Others}, func() error {
		x := it
		x.Kind = KindRole
		x.Single = caps[x.Role].Single
		h.Items = append(h.Items, x)
		return nil
	}); err != nil {
		return nil, err
	}
	for _, k := range Kinds[1:] {
		rows, err := tx.Query(ctx, queries[k], memberID)
		if err != nil {
			return nil, err
		}
		var it Item
		if _, err := pgx.ForEachRow(rows, []any{&it.ID, &it.Key, &it.Title, &it.Detail}, func() error {
			x := it
			x.Kind = k
			h.Items = append(h.Items, x)
			return nil
		}); err != nil {
			return nil, err
		}
	}
	return h, nil
}
