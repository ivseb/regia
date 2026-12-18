package devsecops

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

// La finestra dei commit suggerisce candidati. Solo una dichiarazione esplicita vale come inclusione.
func withInclusion(ctx context.Context, tx pgx.Tx, id string, items []ReleaseItem) ([]ReleaseItem, error) {
	var keys []string
	var hash string
	if err := tx.QueryRow(ctx, `select included_keys,payload_sha256 from releases where id=$1`, id).Scan(&keys, &hash); err != nil {
		return nil, err
	}
	pos := map[string]int{}
	for i, it := range items {
		pos[it.ID] = i
		if keys != nil {
			items[i].Proof = "absent"
		} else if it.Commits > 0 {
			items[i].Proof = "commit"
		} else {
			items[i].Proof = "unknown"
		}
	}
	rows, err := tx.Query(ctx, `select e.id::text,e.ref,e.title,t.key,t.name,coalesce(o.name,''),coalesce(o.category,''),e.ref=any($2::text[]),coalesce(m.display_name,'')||' · '||coalesce(a.reason,'')
 from elements e join element_types t on t.tenant_id=e.tenant_id and t.id=e.type_id
 left join options o on o.tenant_id=e.tenant_id and o.id=e.state_id
 left join release_attestations a on a.tenant_id=e.tenant_id and a.release_id=$1 and a.payload_hash=$3 and a.element_id=e.id
 left join members m on m.tenant_id=e.tenant_id and m.id=a.author
 where e.tenant_id=app_tenant() and e.deleted_at is null and e.number is not null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
 and (e.ref=any($2::text[]) or e.id in(select element_id from release_attestations where release_id=$1 and payload_hash=$3)) order by e.ref`, id, keys, hash)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var it ReleaseItem
		var listed *bool
		var reason string
		if err := rows.Scan(&it.ID, &it.Key, &it.Title, &it.Type, &it.TypeName, &it.State, &it.StateCategory, &listed, &reason); err != nil {
			return nil, err
		}
		i, ok := pos[it.ID]
		if !ok {
			it.Group = noteGroup(it.Type)
			i = len(items)
			items = append(items, it)
		}
		if listed != nil && *listed {
			items[i].Proof = "manifest"
		} else {
			items[i].Proof = "attested"
			items[i].Evidence = reason
		}
	}
	return items, rows.Err()
}

type ScopeRemoval struct {
	Key      string    `json:"key"`
	Reason   string    `json:"reason"`
	Baseline bool      `json:"baseline"`
	At       time.Time `json:"at"`
}

func (s *Service) scopeContext(ctx context.Context, tx pgx.Tx, a engine.Actor, d *ReleaseDetail) error {
	d.Office = engine.ActsAsAdmin(a)
	ch := d.Release.Change
	if d.Plan != nil {
		if ch == nil {
			ch = d.Plan.Change
		}
		if e := loadDuties(ctx, tx, d); e != nil {
			return e
		}
	}
	if ch != nil && ch.ElementID != nil {
		ok, e := s.eng.CanRead(ctx, tx, a, *ch.ElementID)
		if e != nil {
			return e
		}
		if ok {
			_, d.ChangeManagers, e = engine.RoleHolders(ctx, tx, *ch.ElementID, []string{"change_manager"})
			if e != nil {
				return e
			}
			_, d.Operations, e = engine.RoleHolders(ctx, tx, *ch.ElementID, []string{"operations_owner"})
			if e != nil {
				return e
			}
		}
	}
	if d.Plan != nil {
		rows, err := tx.Query(ctx, `select e.id::text,e.ref,i.removed_reason,i.baseline,i.removed_at from release_manual_items i join elements e on e.id=i.element_id and e.tenant_id=i.tenant_id where i.plan_id=$1 and i.removed_at is not null and e.deleted_at is null and e.ref is not null order by i.removed_at desc limit 200`, d.Plan.ID)
		if err != nil {
			return err
		}
		type removal struct {
			ScopeRemoval
			id string
		}
		list, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (removal, error) {
			var r removal
			err := row.Scan(&r.id, &r.Key, &r.Reason, &r.Baseline, &r.At)
			return r, err
		})
		if err != nil {
			return err
		}
		for _, r := range list {
			ok, err := s.eng.CanRead(ctx, tx, a, r.id)
			if err != nil {
				return err
			}
			if ok {
				d.Removed = append(d.Removed, r.ScopeRemoval)
			}
		}
	}
	ids := []string{}
	pos := map[string]int{}
	for i, it := range d.Items {
		ids = append(ids, it.ID)
		pos[it.ID] = i
	}
	if err := s.scopeLinks(ctx, tx, a, d, ids, ch); err != nil {
		return err
	}
	if len(ids) == 0 || d.Release.ApplicationID == nil {
		return nil
	}
	// Soltanto casi visibili che verificano l'elemento sulla stessa applicazione e versione.
	rows, err := tx.Query(ctx, `select r.target_id::text,r.source_id::text,i.status
 from test_sets s join test_set_items i on i.tenant_id=s.tenant_id and i.test_set_id=s.id
 join relations r on r.tenant_id=i.tenant_id and r.source_id=i.test_case_id
 join relation_types rt on rt.id=r.type_id and rt.tenant_id=r.tenant_id
 where rt.key='verifies' and r.target_id=any($1::uuid[]) and s.application_element_id=$2 and s.release=$3
 and test_origin_counts(s.origin,s.application_element_id) and not test_set_superseded(s.origin,s.source_key)`, ids, d.Release.ApplicationID, d.Release.Version)
	if err != nil {
		return err
	}
	type result struct{ target, source, status string }
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (result, error) {
		var v result
		err := r.Scan(&v.target, &v.source, &v.status)
		return v, err
	})
	if err != nil {
		return err
	}
	visible := map[string]bool{}
	for _, v := range list {
		ok, seen := visible[v.source]
		if !seen {
			ok, err = s.eng.CanRead(ctx, tx, a, v.source)
			if err != nil {
				return err
			}
			visible[v.source] = ok
		}
		if !ok || v.status == "na" {
			continue
		}
		it := &d.Items[pos[v.target]]
		it.Tests++
		if v.status == "passed" {
			it.Passed++
		}
		if v.status == "failed" || v.status == "blocked" {
			it.Failed++
		}
	}
	return nil
}

type ScopeCard struct {
	Change      string           `json:"change,omitempty"`
	Window      *ScheduledWindow `json:"window,omitempty"`
	ID          string           `json:"id"`
	Version     string           `json:"version"`
	Name        string           `json:"name"`
	Team        string           `json:"team"`
	Environment string           `json:"environment"`
	Date        *string          `json:"date"`
	Frozen      bool             `json:"frozen"`
	Keys        []string         `json:"keys"`
	Done        int              `json:"done"`
}

func (s *Service) ScopeBoard(ctx context.Context, tx pgx.Tx, a engine.Actor) (any, error) {
	if !a.Has(PermRead) {
		return nil, engine.ErrForbidden
	}
	plans, err := s.loadPlans(ctx, tx, "p.status='planned' order by p.planned_for nulls last,p.created_at desc")
	if err != nil {
		return nil, err
	}
	hidden, err := s.eng.HiddenSpaces(ctx, tx, a)
	if err != nil {
		return nil, err
	}
	blocked := map[string]bool{}
	for _, id := range hidden {
		blocked[id] = true
	}
	cards := []ScopeCard{}
	idx := map[string]int{}
	for _, p := range plans {
		if blocked[p.spaceIDForScope] {
			continue
		}
		if p.ApplicationID != nil {
			ok, err := s.eng.CanRead(ctx, tx, a, *p.ApplicationID)
			if err != nil {
				return nil, err
			}
			if !ok {
				continue
			}
		}
		team := sqlval.Deref(p.Application)
		if team == "" {
			team = sqlval.Deref(p.Space)
		}
		idx[p.ID] = len(cards)
		card := ScopeCard{ID: p.ID, Version: p.Version, Name: p.DisplayName, Team: team, Environment: p.Environment, Date: p.PlannedFor, Frozen: p.FrozenAt != nil, Keys: []string{}, Window: p.ScheduledWindow}
		if p.Change != nil {
			card.Change = p.Change.Number
		}
		cards = append(cards, card)
	}
	if len(cards) == 0 {
		return map[string]any{"plans": cards, "manage": CanManageReleases(a)}, nil
	}
	// Stessi vincoli di lettura aggregata dei risultati di ricerca, in una sola
	// interrogazione anche quando i piani contengono migliaia di elementi.
	q := `select i.plan_id::text,e.ref,coalesce(o.category,'')
    from release_manual_items i join release_plans p on p.tenant_id=i.tenant_id and p.id=i.plan_id join elements e on e.tenant_id=i.tenant_id and e.id=i.element_id left join options o on o.id=e.state_id and o.tenant_id=e.tenant_id
    where p.status='planned' and i.removed_at is null and e.ref is not null and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
    and not (e.space_id=any($1::uuid[]))`
	args := []any{append([]string{}, hidden...)}
	if cond := engine.TypeReadSQL("e", a, func(v any) string { args = append(args, v); return "$" + strconv.Itoa(len(args)) }); cond != "" {
		q += " and " + cond
	}
	rows, err := tx.Query(ctx, q+" order by i.added_at", args...)
	if err != nil {
		return nil, err
	}
	type item struct{ p, k, st string }
	items, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (item, error) {
		var i item
		err := r.Scan(&i.p, &i.k, &i.st)
		return i, err
	})
	if err != nil {
		return nil, err
	}
	for _, it := range items {
		n, found := idx[it.p]
		if !found {
			continue
		}
		cards[n].Keys = append(cards[n].Keys, it.k)
		if it.st == "done" {
			cards[n].Done++
		}
	}
	return map[string]any{"plans": cards, "manage": CanManageReleases(a)}, nil
}

type ScopeInput struct {
	Duty   string   `json:"duty"`
	Member string   `json:"member"`
	Backup string   `json:"backup"`
	Action string   `json:"action"`
	Plan   string   `json:"plan"`
	From   string   `json:"from"`
	Keys   []string `json:"keys"`
	Reason string   `json:"reason"`
	Name   string   `json:"name"`
}

// SetScope applica tutta la selezione nella transazione della richiesta. Un piano
// consolidato può essere variato solo dal responsabile e con motivazione.
func (s *Service) SetScope(ctx context.Context, tx pgx.Tx, a engine.Actor, in ScopeInput) error {
	if !a.Has(PermRead) || a.MemberID == "" {
		return engine.ErrForbidden
	}
	manager := CanManageReleases(a)
	reason := strings.TrimSpace(in.Reason)
	if len([]rune(reason)) > 1000 || len([]rune(in.Name)) > 160 {
		return engine.Invalid("reason", "testo troppo lungo")
	}
	if !engine.IsUUID(in.Plan) || len(in.Keys) > 100 {
		return engine.Invalid("plan", "piano non valido o più di 100 elementi")
	}
	if in.Action == "confirm" {
		if !manager {
			return engine.ErrForbidden
		}
		if reason == "" || len(in.Keys) != 1 {
			return engine.Invalid("reason", "specifica la prova di inclusione")
		}
		d, err := s.ReleaseDetailOf(ctx, tx, a, in.Plan)
		if err != nil {
			return err
		}
		if d.Release.Voided != nil || d.Plan != nil && d.Plan.Status != "released" {
			return engine.Invalid("plan", "versione non disponibile")
		}
		for _, it := range d.Items {
			if it.Key != in.Keys[0] || it.Proof == "manifest" || it.Proof == "attested" {
				continue
			}
			if it.Proof == "absent" {
				if !engine.ActsAsAdmin(a) {
					return engine.Invalid("reason", "La distinta non comprende questa voce. Richiedi una rettifica o un intervento motivato dell’amministratore.")
				}
				if e := engine.RecordByAdmin(ctx, tx, a, engine.ByAdmin{ElementID: it.ID, Action: "devsecops.release_item.confirm", Reason: reason, NeedReason: true, Extra: map[string]any{"release": d.Release.ID}}); e != nil {
					return e
				}
			}
			tag, err := tx.Exec(ctx, `insert into release_attestations(tenant_id,release_id,element_id,payload_hash,author,reason)
    select tenant_id,id,$2,payload_sha256,$3,$4 from releases where id=$1 and withdrawn_reason is null on conflict do nothing`, d.Release.ID, it.ID, a.MemberID, reason)
			if err != nil {
				return err
			}
			if tag.RowsAffected() != 1 {
				return engine.Invalid("element", "verifica già aggiornata")
			}
			return auditEvent(ctx, tx, a, "devsecops.release_item.confirm", "release", d.Release.ID, map[string]any{"key": it.Key, "reason": reason})
		}
		return engine.ErrNotFound
	}
	if in.From != "" && (!engine.IsUUID(in.From) || in.From == in.Plan || in.Action != "move") {
		return engine.Invalid("from", "scegli un piano diverso")
	}
	if in.Action == "move" && in.From == "" {
		return engine.Required("from", "scegli il piano da cui spostare")
	}
	ids := []string{in.Plan}
	if in.From != "" {
		ids = append(ids, in.From)
	}
	// Ordine stabile anche per due rinvii in direzioni opposte.
	rows, err := tx.Query(ctx, `select id::text,scope_frozen_at is not null,coalesce(application_id::text,''),coalesce(space_id::text,''),version from release_plans where id=any($1::uuid[]) and status='planned' order by id for update`, ids)
	if err != nil {
		return err
	}
	type plan struct {
		id                  string
		frozen              bool
		app, space, version string
	}
	p, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (plan, error) {
		var v plan
		err := row.Scan(&v.id, &v.frozen, &v.app, &v.space, &v.version)
		return v, err
	})
	if err != nil {
		return err
	}
	if len(p) != len(ids) {
		return engine.Invalid("plan", "il piano è cambiato, aggiorna la pagina")
	}
	frozen := false
	version := ""
	for _, v := range p {
		if v.id == in.Plan {
			version = v.version
		}
		frozen = frozen || v.frozen
		if v.space != "" {
			rights, err := s.eng.Rights(ctx, tx, a, v.space)
			if err != nil {
				return err
			}
			if !rights.Read {
				return engine.ErrForbidden
			}
		}
		if v.app != "" {
			ok, err := s.eng.CanRead(ctx, tx, a, v.app)
			if err != nil {
				return err
			}
			if !ok {
				return engine.ErrForbidden
			}
		}
	}
	if in.Action == "duty" {
		if !manager {
			return engine.ErrForbidden
		}
		return setDuty(ctx, tx, a, in)
	}
	if in.Action == "freeze" || in.Action == "name" {
		if !manager {
			return engine.ErrForbidden
		}
		if in.Action == "freeze" {
			if frozen {
				return engine.Invalid("plan", "già consolidato")
			}
			if _, err = tx.Exec(ctx, `update release_plans set scope_frozen_at=now() where id=$1`, in.Plan); err != nil {
				return err
			}
			_, err = tx.Exec(ctx, `update release_manual_items set baseline=true where plan_id=$1 and removed_at is null`, in.Plan)
		} else {
			_, err = tx.Exec(ctx, `update release_plans set display_name=$2 where id=$1`, in.Plan, strings.TrimSpace(in.Name))
		}
		if err != nil {
			return err
		}
		return auditEvent(ctx, tx, a, "devsecops.release_plan."+in.Action, "release_plan", in.Plan, map[string]any{"version": version, "name": in.Name})
	}
	if len(in.Keys) == 0 || in.Action != "move" && in.Action != "assign" && in.Action != "remove" {
		return engine.Invalid("keys", "seleziona gli elementi")
	}
	if frozen && !manager {
		return engine.ErrForbidden
	}
	if frozen && reason == "" {
		return engine.InvalidCode("validation.reason_required", "reason", "indica il motivo della variazione")
	}
	if reason == "" {
		reason = "Pianificazione · " + version
	}
	old := in.From
	if in.Action == "remove" {
		old = in.Plan
	}
	for _, key := range in.Keys {
		el, err := s.eng.Get(ctx, tx, a, key)
		if err != nil {
			return err
		}
		if el.Key == "" {
			return engine.ErrNotFound
		}
		if !manager {
			for _, v := range p {
				if v.space != "" && v.space != el.SpaceID {
					return engine.ErrForbidden
				}
			}
			if !a.Has("element.write") {
				return engine.ErrForbidden
			}
			if err = s.eng.CheckUpdate(ctx, tx, a, el, engine.UpdateInput{}); err != nil {
				return err
			}
			if err = s.eng.CheckEditable(ctx, tx, el); err != nil {
				return err
			}
		}
		if old != "" {
			var id string
			err = tx.QueryRow(ctx, `update release_manual_items set removed_at=now(),removed_by=$1,removed_reason=$2 where plan_id=$3 and element_id=$4 and removed_at is null returning id::text`, a.MemberID, reason, old, el.ID).Scan(&id)
			if errors.Is(err, pgx.ErrNoRows) {
				return engine.Invalid("keys", "%s non è più nel piano", el.Key)
			}
			if err != nil {
				return err
			}
			if err = auditEvent(ctx, tx, a, "devsecops.release_item.remove", "release_item", id, map[string]any{"plan": old, "key": el.Key, "reason": reason, "destination": in.Plan}); err != nil {
				return err
			}
		}
		if in.Action == "remove" {
			continue
		}
		id := db.NewID()
		tag, err := tx.Exec(ctx, `insert into release_manual_items(tenant_id,id,plan_id,element_id,reason,added_by) select app_tenant(),$1,$2,$3,$4,$5 where not exists(select 1 from release_manual_items where plan_id=$2 and element_id=$3 and removed_at is null)`, id, in.Plan, el.ID, reason, a.MemberID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() > 0 {
			if err = auditEvent(ctx, tx, a, "devsecops.release_item.add", "release_item", id, map[string]any{"plan": in.Plan, "key": el.Key, "reason": reason, "from": old}); err != nil {
				return err
			}
		}
	}
	return nil
}

type ReleaseDuty struct {
	Duty       string `json:"duty"`
	Member     string `json:"member"`
	Name       string `json:"name"`
	Active     bool   `json:"active"`
	Backup     string `json:"backup"`
	Substitute string `json:"substitute"`
	Available  bool   `json:"available"`
}

func loadDuties(ctx context.Context, tx pgx.Tx, d *ReleaseDetail) error {
	rows, err := tx.Query(ctx, `select x.duty,m.id::text,m.display_name,m.status='active',coalesce(b.id::text,''),coalesce(b.display_name,''),coalesce(b.status='active',false)
 from release_duties x join members m on m.tenant_id=x.tenant_id and m.id=x.member_id
 left join members b on b.tenant_id=x.tenant_id and b.id=x.substitute_id where x.plan_id=$1 order by x.duty`, d.Plan.ID)
	if err != nil {
		return err
	}
	d.Duties, err = pgx.CollectRows(rows, pgx.RowToStructByPos[ReleaseDuty])
	return err
}

// Nomine operative per la finestra, non concedono permessi o deleghe di firma.
func setDuty(ctx context.Context, tx pgx.Tx, a engine.Actor, in ScopeInput) error {
	switch in.Duty {
	case "owner", "executor", "authorizer", "acceptance":
	default:
		return engine.Invalid("duty", "Indica la responsabilità")
	}
	if in.Member == "" && in.Backup == "" {
		if _, e := tx.Exec(ctx, "delete from release_duties where plan_id=$1 and duty=$2", in.Plan, in.Duty); e != nil {
			return e
		}
	} else {
		if in.Member == in.Backup || !engine.IsUUID(in.Member) || in.Backup != "" && !engine.IsUUID(in.Backup) {
			return engine.Invalid("member", "Indica titolare e supplente distinti")
		}
		ids := []string{in.Member}
		if in.Backup != "" {
			ids = append(ids, in.Backup)
		}
		var n int
		if err := tx.QueryRow(ctx, `select count(*) from members where id=any($1::uuid[]) and status='active' and member_type='standard'`, ids).Scan(&n); err != nil {
			return err
		}
		if n != len(ids) {
			return engine.Invalid("member", "Usa persone attive dell’organizzazione")
		}
		var conflict bool
		if err := tx.QueryRow(ctx, `select exists(select 1 from release_duties where plan_id=$1 and duty<>$2
 and (duty='executor' or $2='executor') and (member_id=any($3::uuid[]) or substitute_id=any($3::uuid[])))`, in.Plan, in.Duty, ids).Scan(&conflict); err != nil {
			return err
		}
		if conflict && !engine.ActsAsAdmin(a) {
			return engine.Invalid("member", "Separa l’esecutore dagli altri incarichi, comprese le sostituzioni")
		}
		if conflict {
			if err := engine.RecordByAdmin(ctx, tx, a, engine.ByAdmin{Action: "devsecops.release_plan.duty", NeedReason: true, Extra: map[string]any{"plan": in.Plan}}); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `insert into release_duties(tenant_id,plan_id,duty,member_id,substitute_id) values(app_tenant(),$1,$2,$3,nullif($4,'')::uuid)
 on conflict(tenant_id,plan_id,duty) do update set member_id=excluded.member_id,substitute_id=excluded.substitute_id`, in.Plan, in.Duty, in.Member, in.Backup); err != nil {
			return err
		}
	}
	return auditEvent(ctx, tx, a, "devsecops.release_plan.duty", "release_plan", in.Plan, map[string]any{"duty": in.Duty, "member": in.Member, "backup": in.Backup})
}
