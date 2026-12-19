package programs

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"regia/internal/engine"
	"regia/internal/engine/notify"
	"regia/internal/platform/audit"
	"strings"
)

type Report struct {
	Program     string `json:"program"`
	Application string `json:"application"`
	Request     string `json:"request"`
	Headline    string `json:"headline"`
	Observed    string `json:"observed"`
	Expected    string `json:"expected"`
	Impact      string `json:"impact"`
	Urgency     string `json:"urgency"`
	Severity    string `json:"severity"`
	Origin      string `json:"origin"`
	Reason      string `json:"reason"`
}

func (r Report) valid() bool {
	if !engine.IsUUID(r.Request) || !engine.IsUUID(r.Program) || !engine.IsUUID(r.Application) {
		return false
	}
	if r.Origin != "production" && r.Origin != "exploratory" && r.Origin != "delivery" {
		return false
	}
	if !validSeverity(r.Severity) {
		return false
	}
	for _, s := range []string{r.Headline, r.Observed, r.Expected, r.Impact, r.Urgency} {
		if strings.TrimSpace(s) == "" || len(s) > 4000 {
			return false
		}
	}
	return len(r.Headline) <= 500
}
func validSeverity(s string) bool {
	return s == "critical" || s == "high" || s == "medium" || s == "low"
}

// ReportDefect crea solo il bug nel team configurato. La chiave della richiesta
// protegge anche dal doppio invio contemporaneo dopo una perdita di connessione.
func ReportDefect(ctx context.Context, tx pgx.Tx, eng *engine.Service, a engine.Actor, r Report) (string, error) {
	if !r.valid() {
		return "", invalid(ctx)
	}
	if err := audit.LockChain(ctx, tx); err != nil {
		return "", err
	}
	var team, space, id string
	err := tx.QueryRow(ctx, `select t.id,s.key from program_applications x join org_units t on t.id=x.team_id and not t.archived
 join spaces s on s.id=t.space_id and not s.archived and coalesce(s.settings->>'access','')<>'restricted'
 join elements e on e.id=x.application_id and e.deleted_at is null and e.confidential_root_id is null
 join org_units w on w.id=x.program_id and w.kind='program' and not w.archived
 where x.program_id=$1 and x.application_id=$2 and ($4 or exists(select from program_duties($3) d
 where d.program_id=x.program_id and d.duty in ('coordinate','business','test')))`, r.Program, r.Application, a.MemberID, engine.ActsAsAdmin(a)).Scan(&team, &space)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", engine.ErrForbidden
	}
	if err != nil {
		return "", err
	}
	err = tx.QueryRow(ctx, `select element_id from shared_defects where reporter_id=$1 and request_id=$2 and program_id=$3 and application_id=$4 and not hidden`, a.MemberID, r.Request, r.Program, r.Application).Scan(&id)
	if err == nil {
		return id, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return "", err
	}
	bug, err := eng.Create(ctx, tx, a, engine.CreateInput{SpaceKey: space, TypeKey: "bug", Title: strings.TrimSpace(r.Headline), BodyText: r.Observed})
	if err != nil {
		return "", err
	}
	if bug.Confidential {
		return "", engine.ErrForbidden
	}
	_, err = tx.Exec(ctx, `insert into shared_defects(tenant_id,element_id,program_id,application_id,team_id,reporter_id,request_id,ref,headline,observed,expected,impact,urgency,severity,origin)
 values(app_tenant(),$1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)`, bug.ID, r.Program, r.Application, team, a.MemberID, r.Request, bug.Key, bug.Title, r.Observed, r.Expected, r.Impact, r.Urgency, r.Severity, r.Origin)
	if err != nil {
		return "", err
	}
	_, err = tx.Exec(ctx, "insert into defect_checks(tenant_id,element_id,member_id) values(app_tenant(),$1,$2)", bug.ID, a.MemberID)
	if err != nil {
		return "", err
	}
	if err = notifyParticipants(ctx, tx, a.MemberID, bug.ID); err != nil {
		return "", err
	}
	return bug.ID, record(ctx, tx, a, "defect.report", "bug", bug.ID, r.Reason)
}

const defectScope = `with scope as (
 select d.*,t.name team,e.title application,program_team_access(d.team_id,$1) or $2 as technical,
 exists(select from defect_checks c where c.element_id=d.element_id and c.member_id=$1 and c.verified_at is null) as assigned,
 exists(select from program_duties($1) g join program_applications x on x.program_id=g.program_id
 where g.program_id=d.program_id and x.application_id=d.application_id and g.duty in ('coordinate','business','test')) as participant
 from shared_defects d join org_units t on t.id=d.team_id join elements e on e.id=d.application_id
 where not d.hidden and e.deleted_at is null and e.confidential_root_id is null
), allowed as (select *,assigned and (participant) as verifier from scope
 where technical or participant) `

func Defects(ctx context.Context, tx pgx.Tx, a engine.Actor) (json.RawMessage, error) {
	var data json.RawMessage
	err := tx.QueryRow(ctx, defectScope+`select coalesce(json_agg(result),'[]') from (
 select d.element_id id,d.ref,d.program_id program,d.team,d.application,d.headline,d.observed,d.expected,d.impact,d.urgency,d.severity,d.stage,d.origin,
 d.version,d.environment,d.revision,d.technical,d.verifier or $2 as verifier,
 array(select json_build_object('id',u.id,'name',m.display_name,'action',u.action,'message',u.message,
 'internal',u.internal,'file',u.file_name,'at',u.created_at) from defect_updates u join members m on m.id=u.author_id
 where u.element_id=d.element_id and (not u.internal or d.technical) order by u.created_at,u.id) as updates
 from allowed d order by d.updated_at desc limit 300) result`, a.MemberID, engine.ActsAsAdmin(a)).Scan(&data)
	if err != nil {
		return nil, err
	}
	var list []map[string]any
	if err = json.Unmarshal(data, &list); err != nil {
		return nil, err
	}
	for _, d := range list {
		p := participant{Stage: d["stage"].(string), Technical: d["technical"].(bool), Verifier: d["verifier"].(bool)}
		var actions []string
		for _, action := range []string{"comment", "internal", "analysis", "fixing", "ready", "available", "withdraw", "verified", "reopened", "blocked"} {
			if p.allows(action) {
				actions = append(actions, action)
			}
		}
		d["actions"] = actions
	}
	return json.Marshal(list)
}

type Update struct {
	Revision    int    `json:"revision"`
	Action      string `json:"action"`
	Message     string `json:"message"`
	Version     string `json:"version"`
	Environment string `json:"environment"`
	Reason      string `json:"reason"`
	File        string `json:"-"`
	Hash        string `json:"-"`
}
type participant struct {
	Stage               string
	Technical, Verifier bool
	Revision            int
}

func participantOf(ctx context.Context, tx pgx.Tx, a engine.Actor, id string) (participant, error) {
	var p participant
	err := tx.QueryRow(ctx, defectScope+`select stage,technical,verifier,revision from allowed where element_id::text=$3`, a.MemberID, engine.ActsAsAdmin(a), id).Scan(&p.Stage, &p.Technical, &p.Verifier, &p.Revision)
	if errors.Is(err, pgx.ErrNoRows) {
		return p, engine.ErrNotFound
	}
	return p, err
}

func (p participant) allows(action string) bool {
	switch action {
	case "comment", "attach":
		return true
	case "internal":
		return p.Technical
	case "analysis":
		return p.Technical && (p.Stage == "reported" || p.Stage == "reopened")
	case "fixing":
		return p.Technical && p.Stage == "analysis"
	case "ready":
		return p.Technical && p.Stage == "fixing"
	case "available":
		return p.Technical && (p.Stage == "ready" || p.Stage == "blocked")
	case "withdraw":
		return p.Technical && (p.Stage == "available" || p.Stage == "blocked")
	case "verified", "reopened", "blocked":
		return p.Verifier && p.Stage == "available"
	}
	return false
}

func ChangeDefect(ctx context.Context, tx pgx.Tx, a engine.Actor, id string, u Update) error {
	if !engine.IsUUID(id) || len(u.Message) > 6000 {
		return invalid(ctx)
	}
	if err := audit.LockChain(ctx, tx); err != nil {
		return err
	}
	p, err := participantOf(ctx, tx, a, id)
	if err != nil {
		return err
	}
	if engine.ActsAsAdmin(a) {
		p.Verifier = true
	}
	if !p.allows(u.Action) {
		return engine.ErrForbidden
	}
	if !u.valid() {
		return invalid(ctx)
	}
	text := strings.TrimSpace(u.Message)
	if u.changesStage() {
		if u.Revision != p.Revision {
			return engine.ErrConflict
		}
		if err = changeStage(ctx, tx, a, id, u); err != nil {
			return err
		}
	}
	_, err = tx.Exec(ctx, `insert into defect_updates(tenant_id,element_id,author_id,action,message,internal,file_name,file_hash)
 values(app_tenant(),$1,$2,$3,$4,$5,$6,$7)`, id, a.MemberID, u.Action, text, u.Action == "internal", u.File, u.Hash)
	if err != nil {
		return err
	}
	if u.Action != "internal" {
		if err = notifyParticipants(ctx, tx, a.MemberID, id); err != nil {
			return err
		}
	}
	return record(ctx, tx, a, "defect."+u.Action, "bug", id, u.Reason)
}

func changeStage(ctx context.Context, tx pgx.Tx, a engine.Actor, id string, u Update) error {
	stage := u.Action
	switch stage {
	case "withdraw":
		stage = "ready"
	case "verified":
		tag, err := tx.Exec(ctx, `update defect_checks c set verified_at=now() where element_id=$1 and verified_at is null and (member_id=$2 or $3)
 and (item_id is null or exists(select from test_set_items i join test_sets original on original.id=i.test_set_id
 join test_set_items proof on proof.test_case_id=i.test_case_id and proof.variant=i.variant
 join test_sets s on proof.test_set_id=s.id and s.project_element_id=original.project_element_id
 join shared_defects d on d.element_id=c.element_id and d.application_id=s.application_element_id
 join test_runs r on r.item_id=proof.id and r.status='passed' and r.tester_member_id=c.member_id and r.completed_at>=d.available_at
 where i.id=c.item_id and proof.status='passed' and s.release=d.version and s.environment=d.environment))`, id, a.MemberID, engine.ActsAsAdmin(a))
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return invalid(ctx)
		}
	case "reopened", "available":
		if _, err := tx.Exec(ctx, "update defect_checks set verified_at=null where element_id=$1", id); err != nil {
			return err
		}
	}
	tag, err := tx.Exec(ctx, `update shared_defects set stage=case when $2='verified' and exists(
 select from defect_checks where element_id=$1 and verified_at is null) then 'available' else $2 end,
 available_at=case when $2='available' then now() else available_at end, version=case when $2='available' then $3 else version end,environment=case when $2='available' then $4 else environment end,
 revision=revision+1,updated_at=now() where element_id=$1 and revision=$5`, id, stage, u.Version, u.Environment, u.Revision)
	if err == nil && tag.RowsAffected() == 0 {
		return engine.ErrConflict
	}
	return err
}

func Evidence(ctx context.Context, tx pgx.Tx, a engine.Actor, id string) (name, hash string, err error) {
	err = tx.QueryRow(ctx, defectScope+`select u.file_name,u.file_hash from defect_updates u join allowed d on d.element_id=u.element_id
 where u.id::text=$3 and not u.internal and u.file_hash<>''`, a.MemberID, engine.ActsAsAdmin(a), id).Scan(&name, &hash)
	if errors.Is(err, pgx.ErrNoRows) {
		err = engine.ErrNotFound
	}
	return
}

func MayAttach(ctx context.Context, tx pgx.Tx, a engine.Actor, id string) error {
	_, err := participantOf(ctx, tx, a, id)
	return err
}

func (u Update) changesStage() bool {
	return u.Action != "comment" && u.Action != "internal" && u.Action != "attach"
}

// Il riferimento interno consente di ricontrollare il destinatario prima
// della consegna. L'avviso non contiene chiavi, nomi né testo libero.
func notifyParticipants(ctx context.Context, tx pgx.Tx, actor, id string) error {
	var ids []string
	err := tx.QueryRow(ctx, `select array(select distinct person::text from shared_defects d join org_units t on t.id=d.team_id
 cross join lateral (select t.manager_id person union select member_id from defect_checks where element_id=d.element_id
 union select d.reporter_id) r where d.element_id=$1 and person<>$2
 and (program_team_access(t.id,person) or exists(select from program_duties(person) a
 where a.program_id=d.program_id and duty in ('coordinate','business','test'))))`, id, actor).Scan(&ids)
	if err != nil {
		return err
	}
	_, err = notify.EmitDirect(ctx, tx, notify.KindProgram, ids, map[string]any{"_defect": id})
	return err
}

func (u Update) valid() bool {
	text := strings.TrimSpace(u.Message)
	if (u.Action == "attach" && u.Hash == "") || (text == "" && u.Action != "attach" && u.Action != "verified") {
		return false
	}
	if u.Action == "available" && (strings.TrimSpace(u.Version) == "" || strings.TrimSpace(u.Environment) == "") {
		return false
	}
	return true
}
