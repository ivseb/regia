package projects

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
)

// SAL e deliverable in attesa (verifica di usabilità, G23): l'elenco di ciò che il fornitore ha
// dichiarato o consegnato e che aspetta l'accettazione, con il collegamento diretto e la decisione in
// un passo. Lo leggono la Panoramica del progetto e «Da fare». In «Da fare» le voci vanno ai PM del
// progetto e, se il progetto non ne ha, al PMO: gli stessi destinatari della notifica (notifyPM).

// Waiting è un SAL dichiarato o un deliverable consegnato, da accettare o respingere.
type Waiting struct {
	Kind        string    `json:"kind"` // claim | deliverable
	ID          string    `json:"id"`
	Key         string    `json:"key"`
	Title       string    `json:"title"`  // del deliverable; per il SAL il numero
	Number      int       `json:"number"` // del SAL
	Percent     *float64  `json:"percent"`
	AmountCents *int64    `json:"amount_cents"`
	Project     Ref       `json:"project"`
	WorkPackage Ref       `json:"work_package"`
	By          *string   `json:"by"`
	Since       time.Time `json:"since"`
	Note        string    `json:"note"`
	CanDecide   bool      `json:"can_decide"`
}

// waitingSQL: i SAL dichiarati e i deliverable consegnati; $1 e il filtro sui progetti si aggiungono.
const waitingSQL = `
	with w as (
		select 'claim' kind, c.element_id, c.project_id, c.work_package_id, c.number, c.percent::float8 pct, c.amount_cents amt,
		       c.submitted_by who, e.created_at since, c.note
		from ext_progress_claim c join elements e on e.tenant_id = c.tenant_id and e.id = c.element_id
		where c.status = 'submitted'
		union all
		select 'deliverable', d.element_id, d.project_id, d.work_package_id, 0, null, null, d.delivered_by, coalesce(d.delivered_at, e.updated_at), d.delivery_note
		from ext_deliverable d join elements e on e.tenant_id = d.tenant_id and e.id = d.element_id
		where d.status = 'delivered')
	select w.kind, e.id::text, e.ref, e.title, w.number, w.pct, w.amt,
	       p.id::text, p.ref, p.title, wp.id::text, wp.ref, wp.title,
	       m.display_name, w.since, w.note
	from w
	join elements e on e.tenant_id = app_tenant() and e.id = w.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
	join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
	join elements p on p.tenant_id = e.tenant_id and p.id = w.project_id and p.deleted_at is null and (p.confidential_root_id is null or conf_viewer_ok(p.confidential_root_id))
	join spaces pp on pp.tenant_id = p.tenant_id and pp.id = p.space_id
	join elements wp on wp.tenant_id = e.tenant_id and wp.id = w.work_package_id and wp.deleted_at is null and (wp.confidential_root_id is null or conf_viewer_ok(wp.confidential_root_id))
	join spaces wps on wps.tenant_id = wp.tenant_id and wps.id = wp.space_id
	left join members m on m.tenant_id = e.tenant_id and m.id = w.who
	where `

func scanWaiting(rows pgx.Rows, amounts, decide bool) ([]Waiting, error) {
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Waiting, error) {
		var x Waiting
		err := r.Scan(&x.Kind, &x.ID, &x.Key, &x.Title, &x.Number, &x.Percent, &x.AmountCents, &x.Project.ID, &x.Project.Key, &x.Project.Title,
			&x.WorkPackage.ID, &x.WorkPackage.Key, &x.WorkPackage.Title, &x.By, &x.Since, &x.Note)
		if !amounts {
			x.AmountCents = nil
		}
		x.CanDecide = decide
		return x, err
	})
	if out == nil {
		out = []Waiting{}
	}
	return out, err
}

// WaitingOf: SAL e deliverable in attesa del progetto, per la Panoramica. Gli importi li vede chi
// pianifica; decide il PM o il PMO (canDecide, G20).
func (s *Service) WaitingOf(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) ([]Waiting, error) {
	el, err := s.project(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	plan, err := canPlan(ctx, tx, actor, el.ID)
	if err != nil {
		return nil, err
	}
	decide, err := canDecide(ctx, tx, actor, el.ID)
	if err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, waitingSQL+`w.project_id = $1 order by w.since limit 200`, el.ID)
	if err != nil {
		return nil, err
	}
	return scanWaiting(rows, plan || decide, decide)
}

// pmOrPMOSQL: il membro $1 è PM del progetto w.project_id o, se il progetto non ha PM, è del PMO.
const pmOrPMOSQL = `(exists (select 1 from stakeholders sh join stakeholder_roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id and r.key = 'project_manager'
		where sh.element_id = w.project_id and (sh.member_id = $1 or sh.group_id in (select member_groups($1))))
	or (not exists (select 1 from stakeholders sh join stakeholder_roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id and r.key = 'project_manager'
		where sh.element_id = w.project_id)
	    and exists (select 1 from stakeholders sh join stakeholder_roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id and r.key = 'pmo'
		where sh.element_id = w.project_id and (sh.member_id = $1 or sh.group_id in (select member_groups($1))))))`

// WaitingFor: SAL e deliverable in attesa nei progetti di cui il membro è PM (o PMO, senza PM).
func WaitingFor(ctx context.Context, tx pgx.Tx, memberID string, limit int) ([]Waiting, error) {
	if memberID == "" {
		return []Waiting{}, nil
	}
	// Un progetto annullato o chiuso non aspetta più niente (resolved_at si riempie con «Fatto» e «Annullato»).
	rows, err := tx.Query(ctx, waitingSQL+`p.resolved_at is null and `+pmOrPMOSQL+` order by w.since limit $2`, memberID, limit)
	if err != nil {
		return nil, err
	}
	return scanWaiting(rows, true, true)
}
