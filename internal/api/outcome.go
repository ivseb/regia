package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"regia/internal/engine/approval"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/platform/audit"
	"regia/internal/platform/auth"
	"regia/internal/platform/rbac"
)

type outcomeInput struct {
	Action     string   `json:"action"`
	Metric     string   `json:"metric"`
	Unit       string   `json:"unit"`
	Owner      string   `json:"owner"`
	Source     string   `json:"source"`
	Baseline   *float64 `json:"baseline"`
	Target     *float64 `json:"target"`
	Start      string   `json:"start"`
	Revision   int      `json:"revision"`
	Checkpoint int      `json:"checkpoint"`
	Actual     *float64 `json:"actual"`
	Evidence   string   `json:"evidence"`
	Decision   string   `json:"decision"`
}

const sponsorSQL = `exists(select 1 from stakeholders sh join stakeholder_roles sr on sr.tenant_id=sh.tenant_id and sr.id=sh.role_id where sh.tenant_id=e.tenant_id and sh.element_id=e.id and sr.key='sponsor' and (sh.member_id=$1 or sh.group_id in (select member_groups($1::uuid))))`

func (s *Server) outcome(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	ctx := r.Context()
	a := actorOf(r, p)
	write := r.Method == http.MethodPost
	var in outcomeInput
	if write && !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, !write, http.StatusOK, func(tx pgx.Tx) (any, error) {
		if !a.Has(rbac.ElementRead) {
			return nil, engine.ErrForbidden
		}
		el, err := s.eng.Get(ctx, tx, a, r.PathValue("ref"))
		if err != nil {
			return nil, err
		}
		if el.TypeKey != "business_request" || el.Key == "" {
			return nil, engine.ErrNotFound
		}
		if write {
			if _, err = tx.Exec(ctx, `select id from elements where id=$1 for update`, el.ID); err != nil {
				return nil, err
			}
		}
		var sponsor bool
		var production *string
		err = tx.QueryRow(ctx, `select `+sponsorSQL+`,(select first_day::text from first_production where request_id=e.id) from elements e where e.id=$2`, a.MemberID, el.ID).Scan(&sponsor, &production)
		if err != nil {
			return nil, err
		}
		admin := a.Has(rbac.PortfolioAdmin) || engine.ActsAsAdmin(a)
		rules, e := rbac.Governance(ctx, tx)
		if e != nil {
			return nil, e
		}
		if write {
			if err = s.saveOutcome(ctx, tx, a, el, in, admin, sponsor, production, rules.Benefits); err != nil {
				return nil, err
			}
		}
		var plan []byte
		err = tx.QueryRow(ctx, `select (select jsonb_build_object('metric',v.metric,'unit',v.unit,'owner',v.owner_id,'owner_name',m.display_name,'baseline',v.baseline,'target',v.target,'source',v.source,'start',coalesce(v.start_on,$2::date),'origin',v.origin,'revision',v.revision,
 'steps',(select jsonb_agg(jsonb_build_object('day',c.n,'due',coalesce(v.start_on,$2::date)+c.n,'ready',coalesce(v.start_on,$2::date)+c.n<=current_date,
 'approval_id',o.approval_id,'mine',o.author_id=$3,'actual',o.actual,'evidence',o.evidence,'decision',o.decision,'author',u.display_name,'created',o.created_at,'decider',d.display_name,'decided',o.decided_at) order by c.n)
 from (values(30),(60),(90)) c(n) left join value_observations o on o.tenant_id=v.tenant_id and o.request_id=v.request_id and o.checkpoint=c.n
 left join members u on u.tenant_id=v.tenant_id and u.id=o.author_id left join members d on d.tenant_id=v.tenant_id and d.id=o.decided_by))
 from value_plans v join members m on m.tenant_id=v.tenant_id and m.id=v.owner_id where request_id=$1)`, el.ID, production, a.MemberID).Scan(&plan)
		if err != nil {
			return nil, err
		}
		var obj any
		if len(plan) > 0 {
			if err = json.Unmarshal(plan, &obj); err != nil {
				return nil, err
			}
		}
		return map[string]any{"plan": obj, "production": production, "created": el.CreatedAt, "can_plan": admin || sponsor, "formal": rules.Benefits, "office": engine.ActsAsAdmin(a), "can_decide": sponsor || engine.ActsAsAdmin(a), "admin": admin}, nil
	})
}

func (s *Server) saveOutcome(ctx context.Context, tx pgx.Tx, a engine.Actor, el *engine.Element, in outcomeInput, admin, sponsor bool, prod *string, formal bool) error {
	id := el.ID
	for _, v := range []string{in.Metric, in.Unit, in.Source, in.Evidence, in.Decision} {
		if len([]rune(v)) > 500 {
			return engine.Invalid("value", "massimo 500 caratteri per campo")
		}
	}
	if a.MemberID == "" {
		return engine.ErrForbidden
	}
	switch in.Action {
	case "plan":
		if !admin && !sponsor {
			return engine.ErrForbidden
		}
		if strings.TrimSpace(in.Metric) == "" || strings.TrimSpace(in.Unit) == "" || strings.TrimSpace(in.Source) == "" || !engine.IsUUID(in.Owner) || in.Baseline == nil || in.Target == nil || *in.Target == *in.Baseline {
			return engine.Invalid("value", "specifica indicatore, fonte, responsabile e obiettivo diverso dal valore iniziale")
		}
		start := prod
		origin := "production"
		if in.Start != "" && (prod == nil || *prod != in.Start) {
			day, err := time.Parse(time.DateOnly, in.Start)
			if err != nil || day.After(time.Now()) {
				return engine.Invalid("start", "indica una data di esercizio effettiva")
			}
			start = &in.Start
			origin = "manual"
		}
		tag, err := tx.Exec(ctx, `insert into value_plans(tenant_id,request_id,metric,unit,source,baseline,target,owner_id,start_on,origin)
 select app_tenant(),$1,$2,$3,$4,$5,$6,$7,$8,$9 from members where id=$7 and status='active' and ($10::int=0 or exists(select 1 from value_plans where request_id=$1 and revision=$10))
 on conflict(tenant_id,request_id) do update set metric=excluded.metric,unit=excluded.unit,source=excluded.source,baseline=excluded.baseline,target=excluded.target,owner_id=excluded.owner_id,start_on=excluded.start_on,origin=excluded.origin,revision=value_plans.revision+1
 where value_plans.revision=$10 and not exists(select 1 from value_observations where request_id=$1)`, id, in.Metric, in.Unit, in.Source, in.Baseline, in.Target, in.Owner, start, origin, in.Revision)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return engine.Invalid("revision", "piano aggiornato o già misurato, verifica anche il responsabile")
		}
	case "measure":
		if in.Checkpoint != 30 && in.Checkpoint != 60 && in.Checkpoint != 90 || in.Actual == nil || strings.TrimSpace(in.Evidence) == "" {
			return engine.Invalid("actual", "indica risultato e riscontro")
		}
		tag, err := tx.Exec(ctx, `insert into value_observations(tenant_id,request_id,checkpoint,actual,evidence,author_id)
 select tenant_id,request_id,$2,$3,$4,$5 from value_plans where request_id=$1 and (owner_id=$5 or $6) and revision=$7 and coalesce(start_on,$8::date)+$2::int<=current_date on conflict do nothing`, id, in.Checkpoint, in.Actual, in.Evidence, a.MemberID, admin, in.Revision, prod)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return engine.Invalid("actual", "verifica non disponibile per questo responsabile, data o revisione")
		}
		if _, err = tx.Exec(ctx, `update value_plans set start_on=coalesce(start_on,$2::date) where request_id=$1`, id, prod); err != nil {
			return err
		}
		if formal {
			if s.approvals == nil {
				return engine.Invalid("approval", "Motore di approvazione non disponibile")
			}
			ids, _, err := engine.RoleHolders(ctx, tx, id, []string{"sponsor"})
			if err != nil {
				return err
			}
			if len(ids) > 0 {
				rule := approval.Rule{Steps: []approval.Step{{Mode: approval.ModeAny, Approvers: []approval.Approver{{Role: "sponsor"}}}}}
				req, e := s.approvals.OpenSubjectRule(ctx, tx, a, el, "value_review", fmt.Sprintf("Verifica del beneficio · %d giorni", in.Checkpoint), 0, rule)
				if e != nil {
					return e
				}
				if _, e = tx.Exec(ctx, "update value_observations set approval_id=$3 where request_id=$1 and checkpoint=$2", id, in.Checkpoint, req); e != nil {
					return e
				}
			} else if !engine.ActsAsAdmin(a) {
				return engine.Invalid("sponsor", "Serve uno sponsor attivo per la verifica del beneficio")
			}
		}
	case "decide":
		if !sponsor && !engine.ActsAsAdmin(a) {
			return engine.ErrForbidden
		}
		if strings.TrimSpace(in.Decision) == "" {
			return engine.Required("decision", "indica la decisione")
		}
		var personal, managed bool
		if err := tx.QueryRow(ctx, `select exists(select 1 from value_observations where request_id=$1 and checkpoint=$2 and author_id=$3),
 exists(select 1 from value_observations where request_id=$1 and checkpoint=$2 and approval_id is not null)`, id, in.Checkpoint, a.MemberID).Scan(&personal, &managed); err != nil {
			return err
		}
		if managed {
			return engine.Invalid("approval", "Completa la verifica in Approvazioni")
		}
		if personal || !sponsor {
			if !engine.ActsAsAdmin(a) {
				return engine.ErrForbidden
			}
			if e := engine.RecordByAdmin(ctx, tx, a, engine.ByAdmin{Action: "portfolio.value.decide", ElementID: id, NeedReason: true, Reason: in.Decision}); e != nil {
				return e
			}
		}
		tag, err := tx.Exec(ctx, `update value_observations set decision=$3,decided_by=$4,decided_at=now() where request_id=$1 and checkpoint=$2 and decided_at is null`, id, in.Checkpoint, in.Decision, a.MemberID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return engine.Invalid("decision", "misurazione non trovata o già valutata")
		}
	default:
		return engine.Invalid("action", "azione non prevista")
	}
	return audit.Append(ctx, tx, audit.Event{Action: "portfolio.value." + in.Action, EntityType: "element", EntityID: id, ActorAccountID: a.AccountID, ActorMemberID: a.MemberID, IP: a.IP, Payload: map[string]any{"checkpoint": in.Checkpoint, "revision": in.Revision, "metric": in.Metric, "start": in.Start, "baseline": in.Baseline, "target": in.Target, "owner": in.Owner}})
}

func (s *Server) myCheckpoints(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	ctx := r.Context()
	a := actorOf(r, p)
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		if !a.Has(rbac.ElementRead) {
			return nil, engine.ErrForbidden
		}
		rows, err := tx.Query(ctx, `select e.id::text,e.ref,v.metric,n.day, (coalesce(v.start_on,f.first_day)+n.day)::text,o.actual is not null
 from value_plans v join elements e on e.id=v.request_id and e.tenant_id=v.tenant_id and e.deleted_at is null
 cross join (values(30),(60),(90)) n(day)
 left join first_production f on f.request_id=v.request_id and f.tenant_id=v.tenant_id and v.start_on is null
 left join value_observations o on o.tenant_id=v.tenant_id and o.request_id=v.request_id and o.checkpoint=n.day
 where coalesce(v.start_on,f.first_day)+n.day<=current_date and ((o.actual is null and v.owner_id=$1) or (o.actual is not null and o.decision='' and `+sponsorSQL+`)) order by 5,e.ref`, a.MemberID)
		if err != nil {
			return nil, err
		}
		type reminder struct {
			ID     string `json:"-"`
			Key    string `json:"key"`
			Metric string `json:"metric"`
			Day    int    `json:"day"`
			Due    string `json:"due"`
			Review bool   `json:"review"`
		}
		items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (reminder, error) {
			var v reminder
			err := row.Scan(&v.ID, &v.Key, &v.Metric, &v.Day, &v.Due, &v.Review)
			return v, err
		})
		if err != nil {
			return nil, err
		}
		out := []reminder{}
		for _, it := range items {
			ok, err := s.eng.CanRead(ctx, tx, a, it.ID)
			if err != nil {
				return nil, err
			}
			if ok {
				out = append(out, it)
			}
		}
		return map[string]any{"items": out}, nil
	})
}

func closeValue(ctx context.Context, tx pgx.Tx, a engine.Actor, req, outcome, comment string) error {
	var id string
	var day int
	err := tx.QueryRow(ctx, `update value_observations set decision=$2,decided_by=$3,decided_at=now() where approval_id=$1 and decided_at is null returning request_id::text,checkpoint`, req, strings.TrimSpace(outcome+" "+comment), a.MemberID).Scan(&id, &day)
	if err != nil {
		return err
	}
	return audit.Append(ctx, tx, audit.Event{Action: "portfolio.value.decide", EntityType: "element", EntityID: id, ActorMemberID: a.MemberID, ActorAccountID: a.AccountID, IP: a.IP, Payload: map[string]any{"checkpoint": day, "request_id": req, "outcome": outcome}})
}
