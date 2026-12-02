package knowledge

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
)

// Il lavoro di Knowledge per «Da fare» (verifica di usabilità, G1): le prese visione obbligatorie che
// toccano alla persona e i documenti in revisione in cui è revisore o approvatore. Le condizioni sono
// quelle della pagina «Documenti» (indicators.go, Home): cambia solo il limite.

// ToDo sono le due code della persona.
type ToDo struct {
	Readings []MyReading `json:"readings"`
	Review   []Recent    `json:"review"`
}

// ToDoOf legge le due code dell'attore negli spazi che può leggere.
func (s *Service) ToDoOf(ctx context.Context, tx pgx.Tx, actor engine.Actor, limit int) (*ToDo, error) {
	out := &ToDo{Readings: []MyReading{}, Review: []Recent{}}
	if actor.MemberID == "" {
		return out, nil
	}
	spaces, err := s.Spaces(ctx, tx, actor)
	if err != nil {
		return nil, err
	}
	var ids []string
	for _, sp := range spaces {
		if sp.Rights.Read {
			ids = append(ids, sp.ID)
		}
	}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := tx.Query(ctx, `
		select s.key || '-' || e.number, e.title, s.key, c.name, c.version, c.due_date::text, coalesce(c.due_date < current_date, false)
		from kb_read_campaigns c
		join elements e on e.tenant_id = c.tenant_id and e.id = c.page_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
		join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
		join kb_read_targets t on t.tenant_id = c.tenant_id and t.campaign_id = c.id and t.member_id::text = $2
		where c.status = 'active' and e.space_id = any($1::uuid[])
		  and not exists (select 1 from kb_read_confirms f where f.campaign_id = c.id and f.member_id = t.member_id and f.version >= c.version)
		order by c.due_date nulls last, c.created_at limit $3`, ids, actor.MemberID, limit)
	if err != nil {
		return nil, err
	}
	if out.Readings, err = pgx.CollectRows(rows, pgx.RowToStructByPos[MyReading]); err != nil {
		return nil, err
	}
	rows, err = tx.Query(ctx, `
		select s.key || '-' || e.number, e.title, s.key, s.name, coalesce(o.name, ''), coalesce(o.category, ''),
		       coalesce(k.controlled, false), e.updated_at, coalesce(m.display_name, '')
		from elements e
		join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
		join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id and t.key = 'page'
		left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
		left join kb_pages k on k.tenant_id = e.tenant_id and k.element_id = e.id
		left join members m on m.tenant_id = e.tenant_id and m.id = e.updated_by
		where e.space_id = any($1::uuid[]) and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and not e.is_draft
		  and o.category = 'in_progress' and exists (select 1 from stakeholders sh
			join stakeholder_roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id and r.key in ('doc_reviewer', 'doc_approver')
			where sh.element_id = e.id and (sh.member_id = $2 or sh.group_id in (select member_groups($2))))
		order by e.updated_at limit $3`, ids, actor.MemberID, limit)
	if err != nil {
		return nil, err
	}
	if out.Review, err = pgx.CollectRows(rows, pgx.RowToStructByPos[Recent]); err != nil {
		return nil, err
	}
	if out.Readings == nil {
		out.Readings = []MyReading{}
	}
	if out.Review == nil {
		out.Review = []Recent{}
	}
	return out, nil
}
