// Package programs coordina i programmi senza duplicare i team e gli incarichi.
package programs

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"regia/internal/engine"
	"regia/internal/platform/audit"
	"regia/internal/platform/i18n"
	"regia/internal/platform/sqlval"
	"strings"
	"time"
	"unicode/utf8"
)

type Assignment struct {
	Member string `json:"member"`
	Group  string `json:"group"`
	Team   string `json:"team"`
	Duty   string `json:"duty"`
	Until  string `json:"until"`
}
type Application struct {
	Planner string `json:"planner"`
	ID      string `json:"id"`
	Team    string `json:"team"`
}
type Program struct {
	Triage       string        `json:"triage"`
	ID           string        `json:"id"`
	Revision     int           `json:"revision"`
	Name         string        `json:"name"`
	Mode         string        `json:"mode"`
	Owner        string        `json:"owner"`
	Unit         string        `json:"unit"`
	Descendants  bool          `json:"descendants"`
	Archived     bool          `json:"archived"`
	Until        string        `json:"until"`
	Assignments  []Assignment  `json:"assignments"`
	Applications []Application `json:"applications"`
	Spaces       []string      `json:"spaces"`
	Reason       string        `json:"reason"`
}

func invalid(ctx context.Context) error {
	return engine.InvalidCode("validation.programs.invalid", "program", "%s", i18n.Tc(ctx, "programs.invalid"))
}
func validDate(d string) bool { _, err := time.Parse(time.DateOnly, d); return d == "" || err == nil }
func (a Program) valid() bool {
	if strings.TrimSpace(a.Name) == "" || utf8.RuneCountInString(a.Name) > 120 || !engine.IsUUID(a.Owner) || !validDate(a.Until) || (a.Unit != "" && !engine.IsUUID(a.Unit)) {
		return false
	}
	if a.Mode != "open" && a.Mode != "summary" && a.Mode != "restricted" {
		return false
	}
	return (a.Triage == "" || engine.IsUUID(a.Triage)) && validAssignments(a.Assignments) && validApplications(a.Applications, a.Triage, a.Owner)
}
func validAssignments(entries []Assignment) bool {
	for _, v := range entries {
		n := 0
		for _, id := range []string{v.Member, v.Group, v.Team} {
			if id != "" {
				if !engine.IsUUID(id) {
					return false
				}
				n++
			}
		}
		if n != 1 || !validDate(v.Until) {
			return false
		}
		switch v.Duty {
		case "delivery", "coordinate", "business", "read", "test":
		default:
			return false
		}
	}
	return true
}
func validApplications(apps []Application, triage, owner string) bool {
	seen := map[string]bool{}
	for _, v := range apps {
		if v.Planner != "" && (!engine.IsUUID(v.Planner) || v.Planner == owner) {
			return false
		}
		if !engine.IsUUID(v.ID) || !(engine.IsUUID(v.Team) || v.Team == "" && triage != "") || seen[v.ID] {
			return false
		}
		seen[v.ID] = true
	}
	return true
}
func record(ctx context.Context, tx pgx.Tx, a engine.Actor, action, kind, id, reason string) error {
	if reason == "" {
		reason = engine.ByAdminReasonOf(ctx)
	}
	if engine.ActsAsAdmin(a) && strings.TrimSpace(reason) == "" {
		return engine.ErrByAdminReason("")
	}
	return audit.Append(ctx, tx, audit.Event{ActorAccountID: a.AccountID, ActorMemberID: a.MemberID, IP: a.IP, Action: action, EntityType: kind, EntityID: id, Payload: map[string]any{"reason": strings.TrimSpace(reason)}})
}

func store(ctx context.Context, tx pgx.Tx, a Program) (string, error) {
	var id string
	if !a.valid() {
		return "", invalid(ctx)
	}
	err := tx.QueryRow(ctx, `insert into org_units(tenant_id,id,name,kind,manager_id,parent_id,visibility,expires_on,archived,triage_id)
 select app_tenant(),coalesce($1::uuid,gen_random_uuid()),$2,'program',m.id,$5,$3,$6::text::date,$7,$9 from members m
 where m.id=$4 and m.status='active' and (($1 is null and $8=0) or exists(select from org_units where id=$1 and kind='program' and revision=$8))
 on conflict(tenant_id,id) do update set name=$2,visibility=$3,manager_id=$4,parent_id=$5,
 expires_on=$6::text::date,archived=$7,triage_id=$9,revision=org_units.revision+1
 where org_units.kind='program' and org_units.revision=$8
 returning id::text`, sqlval.Nullable(a.ID), strings.TrimSpace(a.Name), a.Mode, a.Owner, sqlval.Nullable(a.Unit), sqlval.Nullable(a.Until), a.Archived, a.Revision, sqlval.Nullable(a.Triage)).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", engine.ErrConflict
	}
	if err != nil {
		return "", invalid(ctx)
	}
	if err := saveAssignments(ctx, tx, id, a); err != nil {
		return "", err
	}
	if _, err = tx.Exec(ctx, "delete from program_applications where program_id=$1", id); err != nil {
		return "", err
	}
	for _, v := range a.Applications {
		tag, err := tx.Exec(ctx, `insert into program_applications(tenant_id,program_id,application_id,team_id,planner_id)
 select app_tenant(),$1,x.element_id,t.id,$5 from ext_application x join elements e on e.id=x.element_id
 join org_units t on t.id=coalesce($3::uuid,$4::uuid) and t.kind='team' and not t.archived
 join spaces sp on sp.id=t.space_id and not sp.archived and coalesce(sp.settings->>'access','')<>'restricted'
 where x.element_id=$2 and e.deleted_at is null and e.confidential_root_id is null
 and ($5::uuid is null or exists(select from members m where m.id=$5 and m.status='active' and m.member_type<>'supplier'))`, id, v.ID, sqlval.Nullable(v.Team), sqlval.Nullable(a.Triage), sqlval.Nullable(v.Planner))
		if err != nil || tag.RowsAffected() != 1 {
			return "", invalid(ctx)
		}
	}
	if a.Spaces != nil {
		if err := saveSpaces(ctx, tx, id, a.Spaces); err != nil {
			return "", err
		}
	}
	return id, nil
}

// saveAssignments riscrive gli incarichi del programma: la lettura di sistema per l'unità
// collegata (con le sotto-unità, se scelto) e un incarico per ogni compito assegnato.
func saveAssignments(ctx context.Context, tx pgx.Tx, id string, a Program) error {
	if _, err := tx.Exec(ctx, `delete from role_assignments where unit_id=$1
 and role_id in (select id from roles where key like 'unit\_%')`, id); err != nil {
		return err
	}
	if a.Unit != "" {
		if _, err := tx.Exec(ctx, `insert into role_assignments(tenant_id,role_id,unit_id,holder_unit_id,holder_include_sub,origin)
 select app_tenant(),r.id,$1,$2,$3,'system' from roles r where r.key='unit_read'`, id, a.Unit, a.Descendants); err != nil {
			return invalid(ctx)
		}
	}
	for _, v := range a.Assignments {
		tag, err := tx.Exec(ctx, `insert into role_assignments(tenant_id,role_id,unit_id,member_id,group_id,holder_unit_id,expires_at,origin)
 select app_tenant(),r.id,$1,$2,$3,$4,($6::text::date+1)::timestamptz,'manual' from roles r where r.key='unit_'||$5`,
			id, sqlval.Nullable(v.Member), sqlval.Nullable(v.Group), sqlval.Nullable(v.Team), v.Duty, sqlval.Nullable(v.Until))
		if err != nil || tag.RowsAffected() != 1 {
			return invalid(ctx)
		}
	}
	return nil
}

func saveSpaces(ctx context.Context, tx pgx.Tx, id string, spaces []string) error {
	for _, sid := range spaces {
		if !engine.IsUUID(sid) {
			return invalid(ctx)
		}
	}
	if _, err := tx.Exec(ctx, "delete from program_spaces where program_id=$1", id); err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, `insert into program_spaces(tenant_id,program_id,space_id)
 select app_tenant(),$1,s.id from spaces s where s.id=any($2::uuid[]) and not s.archived
 and (s.kind='knowledge' or exists(select from org_units t where t.kind='team' and t.space_id=s.id and not t.archived))`, id, spaces)
	if err != nil {
		return err
	}
	if int(tag.RowsAffected()) != len(spaces) {
		return invalid(ctx)
	}
	return nil
}

// L'anteprima esegue le stesse regole della pubblicazione in un punto di ripristino.
func Save(ctx context.Context, tx pgx.Tx, actor engine.Actor, a Program, preview bool) (json.RawMessage, error) {
	if !actor.Has("tenant.admin") {
		return nil, engine.ErrForbidden
	}
	if a.ID != "" && !engine.IsUUID(a.ID) {
		return nil, invalid(ctx)
	}
	sub, err := tx.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = sub.Rollback(ctx) }()
	before, err := audience(ctx, sub, a.ID)
	if err != nil {
		return nil, err
	}
	id, err := store(ctx, sub, a)
	if err != nil {
		return nil, err
	}
	after, err := audience(ctx, sub, id)
	if err != nil {
		return nil, err
	}
	if !preview {
		// Azione e tipo restano quelli già scritti nel registro, che non si riscrive (catena di hash).
		if err = record(ctx, sub, actor, "area.publish", "work_area", id, a.Reason); err != nil {
			return nil, err
		}
		if err = sub.Commit(ctx); err != nil {
			return nil, err
		}
	}
	return json.Marshal(map[string]any{"id": id, "before": before, "after": after})
}
func audience(ctx context.Context, tx pgx.Tx, id string) (json.RawMessage, error) {
	var data json.RawMessage
	err := tx.QueryRow(ctx, `select coalesce(json_agg(x),'[]') from (
 select m.id,m.display_name as name,array_agg(d.duty order by d.duty) duties,
 array(select e.title from program_applications x join elements e on e.id=x.application_id
 where x.program_id::text=$1 and x.planner_id=m.id and e.deleted_at is null and e.confidential_root_id is null
 and exists(select from program_duties(m.id) a where a.program_id=x.program_id and a.duty in ('business','test','coordinate'))
 order by e.title) planning from members m
 cross join lateral program_duties(m.id) d where d.program_id::text=$1 group by m.id,m.display_name order by m.display_name,m.id) x`, id).Scan(&data)
	return data, err
}
