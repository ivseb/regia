package admin

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// MemberChoice è una persona attiva tra cui scegliere, per le tendine.
type MemberChoice struct {
	ID          string `json:"id"`
	DisplayName string `json:"display_name"`
	MemberType  string `json:"member_type"`
	// Email sotto il nome nelle tendine, per distinguere gli omonimi; solo per
	// chi lavora nell'organizzazione, non per richiedenti e ospiti.
	Email string `json:"email,omitempty"`
	// Service: un utente di servizio (ha solo il ruolo «Pipeline»): scrive per conto della pipeline, non è una persona
	// da mettere in un organo.
	Service bool `json:"service,omitempty"`
}

// MemberChoiceFilter restringe l'elenco delle persone tra cui scegliere.
type MemberChoiceFilter struct {
	// Pattern è la ricerca nel nome (già con i caratteri speciali di LIKE protetti); IDs restringe a quelle voci
	// (mai nil); Limit 0 = tutti.
	Pattern   string
	IDs       []string
	Limit     int
	ShowEmail bool
	// OnlyRelated riduce l'elenco a chi ha in comune con Viewer almeno una richiesta leggibile (chi la ha in carico,
	// gli stakeholder, chi vi ha commentato), per i richiedenti del portale.
	OnlyRelated bool
	Viewer      string
}

// MemberChoices elenca le persone attive che rispondono al filtro, per nome.
func MemberChoices(ctx context.Context, tx pgx.Tx, f MemberChoiceFilter) ([]MemberChoice, error) {
	rows, err := tx.Query(ctx, `select id, display_name, member_type, case when $4 then coalesce(email, '') else '' end,
		exists (select 1 from role_assignments ra join roles ro on ro.tenant_id = ra.tenant_id and ro.id = ra.role_id where ra.member_id = members.id and ra.element_id is null and ra.unit_id is null and ra.discovery_id is null and ra.config_kind is null and ro.key = 'pipeline')
		  and not exists (select 1 from role_assignments ra join roles ro on ro.tenant_id = ra.tenant_id and ro.id = ra.role_id where ra.member_id = members.id and ra.element_id is null and ra.unit_id is null and ra.discovery_id is null and ra.config_kind is null and ro.key is distinct from 'pipeline')
		from members
		where status = 'active' and ($1 = '' or display_name ilike '%' || $1 || '%')
		  and (cardinality($2::text[]) = 0 or id::text = any($2))
		  and (not $5 or id = $6 or exists (
		    select 1 from elements e
		    where e.tenant_id = members.tenant_id and e.deleted_at is null
		      and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
		      and (e.reporter_id = $6 or element_assigned(e.id, $6))
		      and (e.reporter_id = members.id or e.assignee_id = members.id
		           or exists (select 1 from role_assignments sh where sh.element_id = e.id and sh.member_id = members.id)
		           or exists (select 1 from comments c where c.element_id = e.id and c.author_id = members.id))))
		order by display_name, id limit nullif($3, 0)`, f.Pattern, f.IDs, f.Limit, f.ShowEmail, f.OnlyRelated, f.Viewer)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[MemberChoice])
}
