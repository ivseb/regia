package portfolio

import (
	"context"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/platform/audit"
)

const sponsorSQL = `exists(select 1 from stakeholders sh join stakeholder_roles sr on sr.tenant_id=sh.tenant_id and sr.id=sh.role_id where sh.tenant_id=e.tenant_id and sh.element_id=e.id and sr.key='sponsor' and (sh.member_id=$1 or sh.group_id in (select member_groups($1::uuid))))`

func CloseValue(ctx context.Context, tx pgx.Tx, a engine.Actor, req, outcome, comment string) error {
	var id string
	var day int
	err := tx.QueryRow(ctx, `update value_observations set decision=$2,decided_by=$3,decided_at=now() where approval_id=$1 and decided_at is null returning request_id::text,checkpoint`, req, strings.TrimSpace(outcome+" "+comment), a.MemberID).Scan(&id, &day)
	if err != nil {
		return err
	}
	return audit.Append(ctx, tx, audit.Event{Action: "portfolio.value.decide", EntityType: "element", EntityID: id, ActorMemberID: a.MemberID, ActorAccountID: a.AccountID, IP: a.IP, Payload: map[string]any{"checkpoint": day, "request_id": req, "outcome": outcome}})
}

// LockRequest blocca la riga della richiesta fino alla fine della transazione, per serializzare le scritture
// sul piano del beneficio.
func LockRequest(ctx context.Context, tx pgx.Tx, id string) error {
	_, err := tx.Exec(ctx, `select id from elements where id=$1 for update`, id)
	return err
}

// SponsorAndProduction dice se il membro è sponsor della richiesta (di persona o con un gruppo) e quando è
// entrata in produzione, se è entrata.
func SponsorAndProduction(ctx context.Context, tx pgx.Tx, memberID, requestID string) (sponsor bool, production *string, err error) {
	err = tx.QueryRow(ctx, `select `+sponsorSQL+`,(select first_day::text from first_production where request_id=e.id) from elements e where e.id=$2`, memberID, requestID).Scan(&sponsor, &production)
	return sponsor, production, err
}

// ValuePlanJSON dà in JSON il piano del beneficio della richiesta con i passi a 30, 60 e 90 giorni; vuoto
// se il piano non c'è. production è la data di entrata in produzione, da cui contare se il piano non ha un inizio.
func ValuePlanJSON(ctx context.Context, tx pgx.Tx, requestID string, production *string, memberID string) ([]byte, error) {
	var plan []byte
	err := tx.QueryRow(ctx, `select (select jsonb_build_object('metric',v.metric,'unit',v.unit,'owner',v.owner_id,'owner_name',m.display_name,'baseline',v.baseline,'target',v.target,'source',v.source,'start',coalesce(v.start_on,$2::date),'origin',v.origin,'revision',v.revision,
 'steps',(select jsonb_agg(jsonb_build_object('day',c.n,'due',coalesce(v.start_on,$2::date)+c.n,'ready',coalesce(v.start_on,$2::date)+c.n<=current_date,
 'approval_id',o.approval_id,'mine',o.author_id=$3,'actual',o.actual,'evidence',o.evidence,'decision',o.decision,'author',u.display_name,'created',o.created_at,'decider',d.display_name,'decided',o.decided_at) order by c.n)
 from (values(30),(60),(90)) c(n) left join value_observations o on o.tenant_id=v.tenant_id and o.request_id=v.request_id and o.checkpoint=c.n
 left join members u on u.tenant_id=v.tenant_id and u.id=o.author_id left join members d on d.tenant_id=v.tenant_id and d.id=o.decided_by))
 from value_plans v join members m on m.tenant_id=v.tenant_id and m.id=v.owner_id where request_id=$1)`, requestID, production, memberID).Scan(&plan)
	return plan, err
}

// ValuePlan sono i campi con cui si scrive o si rivede il piano del beneficio.
type ValuePlan struct {
	Metric, Unit, Source, Owner, Origin string
	Baseline, Target                    *float64
	Start                               *string
	Revision                            int
}

// SaveValuePlan crea il piano o, se la revisione coincide e nessuna misura è stata registrata, lo aggiorna;
// dice quante righe sono cambiate (0 se il responsabile non è attivo, il piano è cambiato o è già misurato).
func SaveValuePlan(ctx context.Context, tx pgx.Tx, requestID string, v ValuePlan) (int64, error) {
	tag, err := tx.Exec(ctx, `insert into value_plans(tenant_id,request_id,metric,unit,source,baseline,target,owner_id,start_on,origin)
 select app_tenant(),$1,$2,$3,$4,$5,$6,$7,$8,$9 from members where id=$7 and status='active' and ($10::int=0 or exists(select 1 from value_plans where request_id=$1 and revision=$10))
 on conflict(tenant_id,request_id) do update set metric=excluded.metric,unit=excluded.unit,source=excluded.source,baseline=excluded.baseline,target=excluded.target,owner_id=excluded.owner_id,start_on=excluded.start_on,origin=excluded.origin,revision=value_plans.revision+1
 where value_plans.revision=$10 and not exists(select 1 from value_observations where request_id=$1)`, requestID, v.Metric, v.Unit, v.Source, v.Baseline, v.Target, v.Owner, v.Start, v.Origin, v.Revision)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

// RecordObservation registra la misura di un punto di verifica (30, 60 o 90 giorni) se il piano è alla revisione
// indicata, la data è maturata e chi misura è il responsabile (o amministra); dice quante righe ha inserito.
func RecordObservation(ctx context.Context, tx pgx.Tx, requestID string, checkpoint int, actual *float64, evidence, authorID string, asAdmin bool, revision int, production *string) (int64, error) {
	tag, err := tx.Exec(ctx, `insert into value_observations(tenant_id,request_id,checkpoint,actual,evidence,author_id)
 select tenant_id,request_id,$2,$3,$4,$5 from value_plans where request_id=$1 and (owner_id=$5 or $6) and revision=$7 and coalesce(start_on,$8::date)+$2::int<=current_date on conflict do nothing`, requestID, checkpoint, actual, evidence, authorID, asAdmin, revision, production)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

// StartValuePlanAt fissa l'inizio del piano alla data di produzione se non ne ha una.
func StartValuePlanAt(ctx context.Context, tx pgx.Tx, requestID string, production *string) error {
	_, err := tx.Exec(ctx, `update value_plans set start_on=coalesce(start_on,$2::date) where request_id=$1`, requestID, production)
	return err
}

// LinkObservationApproval collega alla misura la richiesta di approvazione che la verifica.
func LinkObservationApproval(ctx context.Context, tx pgx.Tx, requestID string, checkpoint int, approvalID string) error {
	_, err := tx.Exec(ctx, "update value_observations set approval_id=$3 where request_id=$1 and checkpoint=$2", requestID, checkpoint, approvalID)
	return err
}

// ObservationState dice se la misura è stata scritta dal membro e se la sua verifica è già affidata a un'approvazione.
func ObservationState(ctx context.Context, tx pgx.Tx, requestID string, checkpoint int, memberID string) (personal, managed bool, err error) {
	err = tx.QueryRow(ctx, `select exists(select 1 from value_observations where request_id=$1 and checkpoint=$2 and author_id=$3),
 exists(select 1 from value_observations where request_id=$1 and checkpoint=$2 and approval_id is not null)`, requestID, checkpoint, memberID).Scan(&personal, &managed)
	return personal, managed, err
}

// DecideObservation scrive la valutazione della misura se non ce n'è ancora una; dice quante righe ha cambiato.
func DecideObservation(ctx context.Context, tx pgx.Tx, requestID string, checkpoint int, decision, memberID string) (int64, error) {
	tag, err := tx.Exec(ctx, `update value_observations set decision=$3,decided_by=$4,decided_at=now() where request_id=$1 and checkpoint=$2 and decided_at is null`, requestID, checkpoint, decision, memberID)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

// CheckpointReminder è una verifica a 30, 60 o 90 giorni da fare o da valutare.
type CheckpointReminder struct {
	ID     string `json:"-"`
	Key    string `json:"key"`
	Metric string `json:"metric"`
	Day    int    `json:"day"`
	Due    string `json:"due"`
	Review bool   `json:"review"`
}

// MyCheckpoints elenca le verifiche maturate che il membro deve misurare (è il responsabile del piano) o valutare
// (è lo sponsor), per data.
func MyCheckpoints(ctx context.Context, tx pgx.Tx, memberID string) ([]CheckpointReminder, error) {
	rows, err := tx.Query(ctx, `select e.id::text,e.ref,v.metric,n.day, (coalesce(v.start_on,f.first_day)+n.day)::text,o.actual is not null
 from value_plans v join elements e on e.id=v.request_id and e.tenant_id=v.tenant_id and e.deleted_at is null
 cross join (values(30),(60),(90)) n(day)
 left join first_production f on f.request_id=v.request_id and f.tenant_id=v.tenant_id and v.start_on is null
 left join value_observations o on o.tenant_id=v.tenant_id and o.request_id=v.request_id and o.checkpoint=n.day
 where coalesce(v.start_on,f.first_day)+n.day<=current_date and ((o.actual is null and v.owner_id=$1) or (o.actual is not null and o.decision='' and `+sponsorSQL+`)) order by 5,e.ref`, memberID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (CheckpointReminder, error) {
		var v CheckpointReminder
		err := row.Scan(&v.ID, &v.Key, &v.Metric, &v.Day, &v.Due, &v.Review)
		return v, err
	})
}
