package todo

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
)

// RequestMine: richieste attive in cui l'attore ha un ruolo (di persona o con un gruppo).
const RequestMine = `e.deleted_at is null and e.resolved_at is null and not e.is_draft
	and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
	and e.id in (
		select element_id from role_assignments where element_id is not null and assignment_held(member_id, group_id, holder_unit_id, $1)
	)`

// StepIsMine evita che un passo compaia a tutto un gruppo quando c'è già chi lo segue: la presa in
// carico e il rinvio sono di chiunque possa farli; gli altri passi vanno al responsabile della
// richiesta, a chi ha il ruolo di persona e, solo se nessuno dei due c'è, a chi ha il ruolo con un gruppo.
func StepIsMine(ctx context.Context, tx pgx.Tx, memberID string, el *engine.Element, kind string, st *engine.AdvanceStep) (bool, error) {
	if kind == engine.AdvanceTake || kind == engine.AdvanceResubmit {
		return true, nil
	}
	if el.AssigneeID != nil && *el.AssigneeID == memberID {
		return true, nil
	}
	if len(st.Roles) == 0 {
		var direct bool
		err := tx.QueryRow(ctx, `select exists (select 1 from role_assignments where element_id = $1 and member_id = $2)`, el.ID, memberID).Scan(&direct)
		return direct, err
	}
	var mine, others bool
	if err := tx.QueryRow(ctx, `select coalesce(bool_or(sh.member_id = $2), false), coalesce(bool_or(sh.member_id is not null and sh.member_id <> $2), false)
		from role_assignments sh join roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id
		where sh.element_id = $1 and r.key = any($3)`, el.ID, memberID, st.Roles).Scan(&mine, &others); err != nil {
		return false, err
	}
	if mine {
		return true, nil
	}
	if others {
		return false, nil
	}
	if el.AssigneeID != nil {
		ok, err := engine.HasRole(ctx, tx, el.ID, *el.AssigneeID, st.Roles)
		return !ok, err
	}
	return true, nil
}

// MemberHasStakes dice se il membro ha almeno un incarico, di persona o con un gruppo: senza, si evita
// la scansione delle richieste.
func MemberHasStakes(ctx context.Context, tx pgx.Tx, memberID string) (bool, error) {
	var involved bool
	err := tx.QueryRow(ctx, `select exists (select 1 from role_assignments where element_id is not null and assignment_held(member_id, group_id, holder_unit_id, $1))`, memberID).Scan(&involved)
	return involved, err
}

// TypeVersion è un tipo di richiesta con la versione del processo con cui sono state aperte.
type TypeVersion struct{ Type, Version string }

// RequestTypeVersions elenca le coppie tipo e versione di processo delle richieste del membro: le fasi
// da far avanzare dipendono dalla versione, quindi si leggono una volta per coppia.
func RequestTypeVersions(ctx context.Context, tx pgx.Tx, memberID string) ([]TypeVersion, error) {
	rows, err := tx.Query(ctx, `select distinct e.type_id::text, coalesce(e.process_version_id::text, '')
		from elements e join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id and t.key = 'business_request'
		where `+RequestMine, memberID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (TypeVersion, error) {
		var x TypeVersion
		return x, r.Scan(&x.Type, &x.Version)
	})
}

// AdvanceCandidate è una richiesta del membro in una fase da far avanzare, con l'ultimo passaggio di fase:
// da dove arriva, il commento, chi l'ha fatto e quando.
type AdvanceCandidate struct {
	ID, From, Comment, By string
	At                    *time.Time
}

// AdvanceCandidates legge le richieste del membro nelle fasi indicate (chiavi «versione:fase»), le prime 150
// per data di modifica. Lo storico serve solo per quelle: a parità di data si ordina per UUID, e
// l'ultimo passaggio di fase dice se la richiesta è tornata indietro, quando e con quale motivo.
func AdvanceCandidates(ctx context.Context, tx pgx.Tx, memberID string, phases []string) ([]AdvanceCandidate, error) {
	rows, err := tx.Query(ctx, `with candidati as materialized (
		select e.id, e.tenant_id, e.updated_at
		from elements e
		join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id and t.key = 'business_request'
		join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
		where `+RequestMine+`
		  and (coalesce(e.process_version_id::text, '') || ':' || lower(o.name)) = any($2::text[])
		order by e.updated_at, e.id limit 150
	)
	select e.id::text, coalesce(la.from_phase, ''), coalesce(la.comment, ''), coalesce(m.display_name, ''), la.at
		from candidati e
		left join lateral (select a.removed->>'name' from_phase, a.added->>'comment' comment, a.actor_id, a.created_at at
			from activities a where a.tenant_id = e.tenant_id and a.element_id = e.id and a.kind = 'state'
			order by a.id desc limit 1) la on true
		left join members m on m.tenant_id = e.tenant_id and m.id = la.actor_id
		order by e.updated_at, e.id`, memberID, phases)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (AdvanceCandidate, error) {
		var x AdvanceCandidate
		return x, r.Scan(&x.ID, &x.From, &x.Comment, &x.By, &x.At)
	})
}

// ProposedWorkPackage è un work package proposto, con il progetto a cui appartiene.
type ProposedWorkPackage struct{ ID, ProjectKey, ProjectTitle, ProjectID string }

// ProposedWorkPackages legge i work package da fare dei progetti aperti in cui il membro ha un ruolo, anche
// tramite un gruppo.
func ProposedWorkPackages(ctx context.Context, tx pgx.Tx, memberID string) ([]ProposedWorkPackage, error) {
	rows, err := tx.Query(ctx, `select e.id::text, p.ref, p.title, p.id::text
		from ext_work_package w
		join elements e on e.tenant_id = w.tenant_id and e.id = w.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
		join options o on o.tenant_id = e.tenant_id and o.id = e.state_id and o.category = 'todo'
		join elements p on p.tenant_id = w.tenant_id and p.id = w.project_id and p.deleted_at is null and p.resolved_at is null and (p.confidential_root_id is null or conf_viewer_ok(p.confidential_root_id))
		join spaces pp on pp.tenant_id = p.tenant_id and pp.id = p.space_id
		where exists (select 1 from role_assignments sh where sh.element_id = e.id and assignment_held(sh.member_id, sh.group_id, sh.holder_unit_id, $1))
		order by e.due_at nulls last, e.created_at limit 100`, memberID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (ProposedWorkPackage, error) {
		var x ProposedWorkPackage
		return x, r.Scan(&x.ID, &x.ProjectKey, &x.ProjectTitle, &x.ProjectID)
	})
}

// LedTeamIDs elenca i team guidati dal membro, per nome.
func LedTeamIDs(ctx context.Context, tx pgx.Tx, memberID string) ([]string, error) {
	rows, err := tx.Query(ctx, `select id::text from org_units where kind = 'team' and manager_id = $1 order by name`, memberID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// DraftEvidence legge le evidenze in bozza da validare: mai quelle caricate dal membro, salvo che amministri.
// fallback è il segno da attaccare alle voci quando la coda arriva all'amministratore perché nessun altro la gestisce.
func DraftEvidence(ctx context.Context, tx pgx.Tx, memberID string, actsAsAdmin bool, fallback string) ([]Item, error) {
	rows, err := tx.Query(ctx, `select e.id::text, e.ref, e.title, coalesce(m.display_name, ''), e.created_at
		from ext_evidence x
		join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
		join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
		left join members m on m.tenant_id = x.tenant_id and m.id = x.created_by
		where x.status = 'draft' and (x.created_by is distinct from $1::uuid or $2)
		order by e.created_at limit 150`, memberID, actsAsAdmin)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Item, error) {
		var it Item
		var at time.Time
		err := r.Scan(&it.ID, &it.Key, &it.Title, &it.By, &at)
		it.Kind, it.Since, it.Fallback = "evidence", &at, fallback
		return it, err
	})
}

// BIAInReview legge le analisi d'impatto (BIA) in corso, da approvare.
func BIAInReview(ctx context.Context, tx pgx.Tx, fallback string) ([]Item, error) {
	rows, err := tx.Query(ctx, `select e.id::text, e.ref, e.title, coalesce(c.title, ''), coalesce(o.name, ''), e.updated_at
		from ext_bia b
		join elements e on e.tenant_id = b.tenant_id and e.id = b.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
		join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
		join options o on o.tenant_id = e.tenant_id and o.id = e.state_id and o.category = 'in_progress'
		left join elements c on c.tenant_id = b.tenant_id and c.id = b.capability_id and c.deleted_at is null
		order by e.updated_at limit 150`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Item, error) {
		var it Item
		var at time.Time
		err := r.Scan(&it.ID, &it.Key, &it.Title, &it.Context, &it.State, &at)
		it.Kind, it.Since, it.Fallback = "bia", &at, fallback
		return it, err
	})
}
