package setup

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// count esegue una query che restituisce un solo numero.
func count(ctx context.Context, tx pgx.Tx, sql string) (int, error) {
	var n int
	err := tx.QueryRow(ctx, sql).Scan(&n)
	return n, err
}

// LastAppliedModel è il modello applicato per ultimo (vuoto se nessuno).
func LastAppliedModel(ctx context.Context, tx pgx.Tx) (string, error) {
	var model string
	err := tx.QueryRow(ctx, `select coalesce((select key from setup_applied_models where kind = 'model' order by applied_at desc limit 1), '')`).Scan(&model)
	return model, err
}

// ReviewedSteps elenca i passi della configurazione guidata che qualcuno ha riguardato.
func ReviewedSteps(ctx context.Context, tx pgx.Tx) ([]string, error) {
	rows, err := tx.Query(ctx, `select step from setup_reviewed_steps`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// IsClosed dice se la configurazione guidata è stata chiusa.
func IsClosed(ctx context.Context, tx pgx.Tx) (bool, error) {
	var closed bool
	err := tx.QueryRow(ctx, `select exists (select 1 from setup_state)`).Scan(&closed)
	return closed, err
}

// SetClosed chiude o riapre la configurazione guidata.
func SetClosed(ctx context.Context, tx pgx.Tx, closed bool, memberID string) error {
	var err error
	if closed {
		_, err = tx.Exec(ctx, `insert into setup_state (tenant_id, closed_by) values (app_tenant(), $1)
					on conflict (tenant_id) do update set closed_by = excluded.closed_by, closed_at = now()`, memberID)
	} else {
		_, err = tx.Exec(ctx, `delete from setup_state`)
	}
	return err
}

// SetStepReviewed segna o toglie il «riguardato» di un passo.
func SetStepReviewed(ctx context.Context, tx pgx.Tx, step, memberID string, reviewed bool) error {
	var err error
	if reviewed {
		_, err = tx.Exec(ctx, `insert into setup_reviewed_steps (tenant_id, step, reviewed_by) values (app_tenant(), $1, $2)
					on conflict (tenant_id, step) do update set reviewed_by = excluded.reviewed_by, reviewed_at = now()`, step, memberID)
	} else {
		_, err = tx.Exec(ctx, `delete from setup_reviewed_steps where step = $1`, step)
	}
	return err
}

// LanguageRows conta le righe della lingua dell'organizzazione.
func LanguageRows(ctx context.Context, tx pgx.Tx) (int, error) {
	return count(ctx, tx, `select count(*) from tenant_language`)
}

// ModuleRows conta i moduli di cui il tenant ha deciso lo stato.
func ModuleRows(ctx context.Context, tx pgx.Tx) (int, error) {
	return count(ctx, tx, `select count(*) from tenant_modules`)
}

// MembersAndInvitations conta le persone e gli inviti.
func MembersAndInvitations(ctx context.Context, tx pgx.Tx) (int, error) {
	return count(ctx, tx, `select (select count(*) from members) + (select count(*) from invitations)`)
}

// ActiveTeams conta i team non archiviati.
func ActiveTeams(ctx context.Context, tx pgx.Tx) (int, error) {
	return count(ctx, tx, `select count(*) from org_units where kind = 'team' and not archived`)
}

// ActiveSpaces conta gli spazi non archiviati.
func ActiveSpaces(ctx context.Context, tx pgx.Tx) (int, error) {
	return count(ctx, tx, `select count(*) from spaces where not archived`)
}

// SpacesWithoutLead conta gli spazi di documentazione e quelli di consegna dei team senza responsabile.
func SpacesWithoutLead(ctx context.Context, tx pgx.Tx) (int, error) {
	return count(ctx, tx, `select (select count(*) from spaces where not archived and kind = 'knowledge' and lead_id is null)
		+ (select count(*) from org_units where kind = 'team' and not archived and space_id is not null and manager_id is null)`)
}

// KnowledgeSpacesWithoutLead conta gli spazi di documentazione senza responsabile.
func KnowledgeSpacesWithoutLead(ctx context.Context, tx pgx.Tx) (int, error) {
	return count(ctx, tx, `select count(*) from spaces where not archived and kind = 'knowledge' and lead_id is null`)
}

// DeliveryTeamsWithoutLead conta i team con spazio di consegna e senza referente.
func DeliveryTeamsWithoutLead(ctx context.Context, tx pgx.Tx) (int, error) {
	return count(ctx, tx, `select count(*) from org_units where kind = 'team' and not archived and space_id is not null and manager_id is null`)
}

// AdaptedRequestProcesses conta le versioni pubblicate oltre la prima del processo delle richieste.
func AdaptedRequestProcesses(ctx context.Context, tx pgx.Tx) (int, error) {
	return count(ctx, tx, `select count(*) from process_versions v join process_definitions d on d.id = v.process_id
		join element_types t on t.id = d.type_id where t.key = 'business_request' and v.status = 'published' and v.number > 1`)
}

// ReviewTypesAndPolicies conta i tipi di valutazione e le regole di approvazione attive.
func ReviewTypesAndPolicies(ctx context.Context, tx pgx.Tx) (int, error) {
	return count(ctx, tx, `select (select count(*) from review_types where not archived) + (select count(*) from approval_policies where active and stage not like '@%')`)
}

// ActiveBodies conta gli organi di governo non archiviati.
func ActiveBodies(ctx context.Context, tx pgx.Tx) (int, error) {
	return count(ctx, tx, `select count(*) from governance_bodies where not archived`)
}

// BodiesWithSeveralMembers conta gli organi con più di un membro.
func BodiesWithSeveralMembers(ctx context.Context, tx pgx.Tx) (int, error) {
	return count(ctx, tx, `select count(*) from (select body_id from governance_body_members group by body_id having count(*) > 1) x`)
}

// PublishedFrameworks conta i cataloghi di norme del tenant con una versione pubblicata.
func PublishedFrameworks(ctx context.Context, tx pgx.Tx) (int, error) {
	return count(ctx, tx, `select count(distinct f.id) from frameworks f join framework_versions v on v.framework_id = f.id
		where f.owner_tenant_id = app_tenant() and v.status = 'published'`)
}

// CodeIntegrations conta le integrazioni attive con GitHub, Gitea o GitLab.
func CodeIntegrations(ctx context.Context, tx pgx.Tx) (int, error) {
	return count(ctx, tx, `select count(*) from integrations where active and kind in ('github', 'gitea', 'gitlab')`)
}

// BusinessRequests conta le richieste di business.
func BusinessRequests(ctx context.Context, tx pgx.Tx) (int, error) {
	return count(ctx, tx, `select count(*) from elements e join element_types t on t.id = e.type_id where t.key = 'business_request'`)
}

// StandardMembers conta le persone attive o invitate di tipo standard.
func StandardMembers(ctx context.Context, tx pgx.Tx) (int, error) {
	return count(ctx, tx, `select count(*) from members where status in ('active','invited') and member_type = 'standard'`)
}

// Invitations conta gli inviti.
func Invitations(ctx context.Context, tx pgx.Tx) (int, error) {
	return count(ctx, tx, `select count(*) from invitations`)
}

// OrgUnits conta le unità organizzative.
func OrgUnits(ctx context.Context, tx pgx.Tx) (int, error) {
	return count(ctx, tx, `select count(*) from org_units`)
}

// TeamsWithoutMembers conta i team non archiviati senza membri.
func TeamsWithoutMembers(ctx context.Context, tx pgx.Tx) (int, error) {
	return count(ctx, tx, `select count(*) from org_units t where t.kind = 'team' and not t.archived and not exists
		(select 1 from unit_members m where m.unit_id = t.id)`)
}

// TeamsWithoutSpace conta i team non archiviati senza spazio di consegna.
func TeamsWithoutSpace(ctx context.Context, tx pgx.Tx) (int, error) {
	return count(ctx, tx, `select count(*) from org_units where kind = 'team' and not archived and space_id is null`)
}

// PublishedVersionsAfterFirst conta le versioni pubblicate oltre la prima di qualunque processo.
func PublishedVersionsAfterFirst(ctx context.Context, tx pgx.Tx) (int, error) {
	return count(ctx, tx, `select count(*) from process_versions where status = 'published' and number > 1`)
}

// ElementTypes conta i tipi di elemento.
func ElementTypes(ctx context.Context, tx pgx.Tx) (int, error) {
	return count(ctx, tx, `select count(*) from element_types`)
}

// ActiveReviewTeams conta le unità non archiviate che valutano per almeno un tipo di valutazione.
func ActiveReviewTeams(ctx context.Context, tx pgx.Tx) (int, error) {
	return count(ctx, tx, `select count(*) from org_units u where not u.archived
		and exists (select 1 from review_types y where y.tenant_id = u.tenant_id and y.unit_id = u.id)`)
}

// ActiveReviewTypes conta i tipi di valutazione non archiviati.
func ActiveReviewTypes(ctx context.Context, tx pgx.Tx) (int, error) {
	return count(ctx, tx, `select count(*) from review_types where not archived`)
}

// ActivePolicies conta le regole di approvazione attive (escluse quelle interne).
func ActivePolicies(ctx context.Context, tx pgx.Tx) (int, error) {
	return count(ctx, tx, `select count(*) from approval_policies where active and stage not like '@%'`)
}

// ReviewTeamsWithoutMembers conta le unità che valutano, non archiviate, senza membri.
func ReviewTeamsWithoutMembers(ctx context.Context, tx pgx.Tx) (int, error) {
	return count(ctx, tx, `select count(*) from org_units u where not u.archived
		and exists (select 1 from review_types y where y.tenant_id = u.tenant_id and y.unit_id = u.id)
		and not exists (select 1 from unit_members m where m.tenant_id = u.tenant_id and m.unit_id = u.id
		  and (m.valid_to is null or m.valid_to >= current_date))`)
}

// RequestReviewTypeKeys elenca le chiavi dei tipi di valutazione di richiesta o di impatto non archiviati.
func RequestReviewTypeKeys(ctx context.Context, tx pgx.Tx) ([]string, error) {
	rows, err := tx.Query(ctx, `select key from review_types where not archived and scope in ('request', 'impact')`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}
