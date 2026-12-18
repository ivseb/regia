package change

import (
	"context"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops"
	"regia/internal/platform/audit"
)

type ScopeTarget struct {
	Digest      string `json:"digest,omitempty"`
	Title       string `json:"title,omitempty"`
	Application string `json:"application"`
	Service     string `json:"service,omitempty"`
	Version     string `json:"version,omitempty"`
	Environment string `json:"environment,omitempty"`
	Origin      string `json:"origin,omitempty"`
}
type ScopeRevision struct {
	Admin     bool          `json:"admin,omitempty"`
	Revision  int           `json:"revision"`
	Legacy    bool          `json:"legacy"`
	Submitted time.Time     `json:"submitted_at"`
	Granted   *time.Time    `json:"granted_at,omitempty"`
	By        string        `json:"by,omitempty"`
	Reason    string        `json:"reason,omitempty"`
	Targets   []ScopeTarget `json:"targets"`
}
type Scope struct {
	Revision   int             `json:"revision"`
	Review     string          `json:"review,omitempty"`
	Targets    []ScopeTarget   `json:"targets"`
	History    []ScopeRevision `json:"history"`
	MayReset   bool            `json:"may_reset"`
	MayConfirm bool            `json:"may_confirm"`
	Stamp      string          `json:"stamp"`
	request    string
}

func beginScope(ctx context.Context, tx pgx.Tx, id, member string) error {
	_, err := tx.Exec(ctx, `with c as (
 update changes set scope_revision=scope_revision+1,scope_review='',authorized_at=null,
 authorized_by=null,authorized_via=null,authorization_ref=null where id=$1
 returning tenant_id,id,element_id,scope_revision)
 insert into change_scope_revisions(tenant_id,change_id,revision,snapshot,submitted_by)
 select tenant_id,id,scope_revision,change_scope_snapshot(tenant_id,id,element_id),nullif($2,'')::uuid from c`, id, member)
	return err
}

// Il controllo vale per ciascuna firma, anche prima del quorum.
func guardScope(ctx context.Context, tx pgx.Tx, element, stage string) error {
	if stage != PhaseInAuthorization || element == "" {
		return nil
	}
	var stale bool
	if err := tx.QueryRow(ctx, `select coalesce((select scope_review<>'' from changes where element_id=$1 for update),false)`, element).Scan(&stale); err != nil {
		return err
	}
	if stale {
		return engine.Invalid("scope", "Il perimetro del change è cambiato. Ritira la richiesta e invia la nuova revisione prima di decidere.")
	}
	return nil
}

// La proiezione degli id usa sempre i diritti di oggi, anche per la storia.
func (s *Service) scope(ctx context.Context, tx pgx.Tx, a engine.Actor, el *engine.Element, id string) (*Scope, error) {
	v := &Scope{History: []ScopeRevision{}, Targets: []ScopeTarget{}}
	rows, err := tx.Query(ctx, `with c as (
 select c.*,change_scope_snapshot(tenant_id,id,element_id) as current_scope from changes c where c.id=$1
 ), versions as (
 select 0 as n,false as legacy,now() as at,null::timestamptz as granted,'' as who,false as admin,'' as reason,current_scope as doc from c
 union all
 (select r.revision,r.legacy,r.submitted_at,r.granted_at,coalesce(m.display_name,''),coalesce(r.decision_ref='amministratore',false),coalesce(r.reason,''),r.snapshot
 from change_scope_revisions r left join members m on m.tenant_id=r.tenant_id and m.id=r.granted_by
 where r.change_id=$1 order by r.revision desc limit 20)
 )
 select c.scope_revision,c.scope_review,md5(c.current_scope::text),v.n,v.legacy,v.at,v.granted,v.who,v.admin,v.reason,
 coalesce((select jsonb_agg(jsonb_build_object('title',e.title,'application',coalesce(nullif(a.code,''),e.ref),'service',coalesce(s.name,''),
 'digest',coalesce(x->>'digest',''),'version',coalesce(x->>'version',''),'environment',coalesce(x->>'env',''),'origin',coalesce(x->>'origin',''))
 order by e.ref,s.name,x->>'env',x->>'version')
 from jsonb_array_elements_text(v.doc->'apps') app
 join elements e on e.tenant_id=c.tenant_id and e.id=app::uuid and e.deleted_at is null
 left join ext_application a on a.tenant_id=c.tenant_id and a.element_id=e.id
 left join lateral jsonb_array_elements(v.doc->'targets') x on x->>'app'=app
 left join services s on s.tenant_id=c.tenant_id and s.id=(x->>'svc')::uuid and s.application_element_id=e.id
 where e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)),'[]')
 from c cross join versions v order by v.n desc`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var r ScopeRevision
		if err := rows.Scan(&v.Revision, &v.Review, &v.Stamp, &r.Revision, &r.Legacy, &r.Submitted, &r.Granted, &r.By, &r.Admin, &r.Reason, &r.Targets); err != nil {
			return nil, err
		}
		if r.Revision == 0 {
			v.Targets = r.Targets
		} else {
			v.History = append(v.History, r)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if v.Review == "" || el.State == PhaseRegistered || el.State == PhaseRejected || el.State == PhaseCancelled {
		v.Review = ""
		return v, nil
	}
	if engine.ActsAsAdmin(a) && el.State != PhaseInAuthorization {
		v.MayConfirm = true
	}
	if el.State == PhaseInAuthorization && s.ap != nil {
		if err := tx.QueryRow(ctx, `select coalesce((select id::text from approval_requests where element_id=$1 and stage=$2 and status='pending' order by requested_at desc limit 1),'')`, el.ID, PolicyStage).Scan(&v.request); err != nil {
			return nil, err
		}
		if v.request != "" {
			_, v.MayReset, err = s.ap.Powers(ctx, tx, a, v.request)
		}
	} else if el.State == PhaseAuthorized || el.State == PhaseInExecution {

		v.MayReset, err = engine.HasRole(ctx, tx, el.ID, a.MemberID, []string{RoleChangeManager})
		v.MayReset = v.MayReset || v.MayConfirm
	}
	return v, err
}

type ReviewInput struct {
	Revision int    `json:"revision"`
	Stamp    string `json:"stamp"`
	Reason   string `json:"reason"`
	Confirm  bool   `json:"confirm"`
}

// Review riapre la preparazione. Solo l'amministratore può assumersi una nuova
// decisione motivata su un change già autorizzato, senza riutilizzare la firma.
func (s *Service) Review(ctx context.Context, tx pgx.Tx, a engine.Actor, ref string, in ReviewInput) (*View, error) {
	el, id, err := s.resolve(ctx, tx, a, ref)
	if err != nil {
		return nil, err
	}
	in.Reason = strings.TrimSpace(in.Reason)
	if in.Reason == "" || len([]rune(in.Reason)) > 500 {
		return nil, engine.Invalid("reason", "Indica la motivazione in un massimo di 500 caratteri.")
	}
	if _, err = tx.Exec(ctx, `select 1 from elements e join changes c on c.element_id=e.id where c.id=$1 for update of e,c`, id); err != nil {
		return nil, err
	}
	el, _, err = s.resolve(ctx, tx, a, el.ID)
	if err != nil {
		return nil, err
	}
	cur, err := s.scope(ctx, tx, a, el, id)
	if err != nil {
		return nil, err
	}
	if cur.Review == "" || cur.Revision != in.Revision || cur.Stamp != in.Stamp {
		return nil, engine.Invalid("scope", "Perimetro aggiornato. Ricarica e verifica i dati.")
	}
	if in.Confirm {
		if !cur.MayConfirm {
			return nil, engine.ErrForbidden
		}
		err = devsecops.SetChangeAuthorized(ctx, tx, a, id, devsecops.ChangeViaResponsabile, "amministratore")
	} else {
		if !cur.MayReset {
			return nil, engine.ErrForbidden
		}
		if cur.request != "" {
			err = s.ap.Withdraw(ctx, tx, a, cur.request, in.Reason)
		} else {
			err = s.eng.ReturnForReview(ctx, tx, a, el.ID, el.State, PhaseRegistered, in.Reason)
		}
	}
	if err != nil {
		return nil, err
	}
	if err = audit.Append(ctx, tx, audit.Event{Action: "devsecops.change.scope_review", EntityType: TypeKey, EntityID: el.ID, ActorAccountID: a.AccountID, ActorMemberID: a.MemberID, IP: a.IP, Payload: map[string]any{"revision": in.Revision, "reason": in.Reason, "by_admin": in.Confirm, "stamp": cur.Stamp}}); err != nil {
		return nil, err
	}
	return s.View(ctx, tx, a, el.ID)
}
