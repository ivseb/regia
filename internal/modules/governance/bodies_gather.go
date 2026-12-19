package governance

import (
	"context"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/platform/audit"
)

// «Riunisci questi organi»: un modello d'avvio applicato accanto a organi che c'erano
// già lascia due organi dello stesso tipo («CAB» e «Comitato modifiche (CAB)»). Riunirli sposta nel primo tutto ciò
// che era del secondo, poi archivia il secondo: membri e gruppi, sedute e finestre (con le loro prenotazioni),
// proposte, passi di approvazione ancora aperti e le regole di «Chi approva» che lo nominano. Con Preview si
// vede cosa si sposta senza toccare niente.

// MergeResult dice cosa si sposta (o cosa si è spostato).
type MergeResult struct {
	From         string `json:"from"`
	Into         string `json:"into"`
	Members      int    `json:"members"` // membri che entrano nell'organo scelto (quelli già presenti non contano)
	Groups       int    `json:"groups"`
	Meetings     int    `json:"meetings"` // sedute e finestre, anche passate
	Bookings     int    `json:"bookings"` // prenotazioni sulle finestre future, che restano valide
	Proposals    int    `json:"proposals"`
	OpenSteps    int    `json:"open_steps"`              // passi di approvazione in attesa dell'organo
	Rules        int    `json:"rules"`                   // regole di «Chi approva» (politiche) che lo nominano
	Owners       int    `json:"owners"`                  // responsabili della configurazione dell'organo
	Secretary    bool   `json:"secretary"`               // l'organo scelto non aveva il segretario: prende quello dell'altro
	ChairInstead string `json:"chair_instead,omitempty"` // presidente dell'organo che si archivia: resta membro, non presiede
	Applied      bool   `json:"applied"`
}

// MergeBodies sposta tutto da `from` a `into` e archivia `from`. Serve chi può creare organi (governo del portafoglio
// o responsabile di tutta l'area); i due organi devono essere dello stesso tipo e non archiviati.
func (s *Service) MergeBodies(ctx context.Context, tx pgx.Tx, actor engine.Actor, from, into string, preview bool) (*MergeResult, error) {
	if err := requireAdmin(ctx, tx, actor); err != nil {
		return nil, err
	}
	if !engine.IsUUID(from) || !engine.IsUUID(into) {
		return nil, engine.ErrNotFound
	}
	if from == into {
		return nil, engine.InvalidCode("validation.governance.merge_same", "into", "scegli un altro organo in cui riunire questo")
	}
	type head struct {
		name, kind string
		archived   bool
		chair, sec *string
		chairName  *string
	}
	load := func(id string) (*head, error) {
		var h head
		err := tx.QueryRow(ctx, `select b.name, b.kind, b.archived, b.chair_id::text, b.secretary_id::text, c.display_name
			from governance_bodies b left join members c on c.tenant_id = b.tenant_id and c.id = b.chair_id where b.id = $1`, id).
			Scan(&h.name, &h.kind, &h.archived, &h.chair, &h.sec, &h.chairName)
		if err == pgx.ErrNoRows {
			return nil, engine.ErrNotFound
		}
		return &h, err
	}
	a, err := load(from)
	if err != nil {
		return nil, err
	}
	b, err := load(into)
	if err != nil {
		return nil, err
	}
	if a.archived || b.archived {
		return nil, engine.InvalidCode("validation.governance.merge_archived", "into", "uno dei due organi è archiviato")
	}
	if a.kind != b.kind {
		return nil, engine.InvalidCode("validation.governance.merge_kind", "into", "si riuniscono solo organi dello stesso tipo")
	}
	res := &MergeResult{From: a.name, Into: b.name}
	count := func(dst *int, sql string, args ...any) error {
		return tx.QueryRow(ctx, sql, args...).Scan(dst)
	}
	if err := count(&res.Members, `select count(*)::int from governance_body_members m where m.body_id = $1
		and not exists (select 1 from governance_body_members x where x.body_id = $2 and x.member_id = m.member_id)`, from, into); err != nil {
		return nil, err
	}
	if err := count(&res.Groups, `select count(*)::int from governance_body_groups g where g.body_id = $1
		and not exists (select 1 from governance_body_groups x where x.body_id = $2 and x.group_id = g.group_id)`, from, into); err != nil {
		return nil, err
	}
	if err := count(&res.Meetings, `select count(*)::int from meetings where body_id = $1`, from); err != nil {
		return nil, err
	}
	if err := count(&res.Bookings, `select count(*)::int from meeting_bookings k join meetings m on m.tenant_id = k.tenant_id and m.id = k.meeting_id
		where m.body_id = $1 and k.status = 'booked'`, from); err != nil {
		return nil, err
	}
	if err := count(&res.Proposals, `select count(*)::int from meeting_proposals where body_id = $1`, from); err != nil {
		return nil, err
	}
	if err := count(&res.OpenSteps, `select count(*)::int from approval_steps where approver_body_id = $1 and decision = 'pending'`, from); err != nil {
		return nil, err
	}
	if err := count(&res.Rules, `select count(*)::int from approval_policies where rules::text like '%' || $1 || '%'`, from); err != nil {
		return nil, err
	}
	if err := count(&res.Owners, `select count(*)::int from config_assignments where kind = 'governance_body' and key = $1`, from); err != nil {
		return nil, err
	}
	res.Secretary = b.sec == nil && a.sec != nil
	if a.chair != nil && (b.chair == nil || *a.chair != *b.chair) && a.chairName != nil {
		res.ChairInstead = *a.chairName
	}
	if preview {
		return res, nil
	}
	steps := []string{
		// Membri e gruppi: chi c'è già nell'organo scelto tiene il voto più ampio.
		`insert into governance_body_members (tenant_id, body_id, member_id, voting)
			select tenant_id, $2::uuid, member_id, voting from governance_body_members where body_id = $1
			on conflict (tenant_id, body_id, member_id) do update set voting = governance_body_members.voting or excluded.voting`,
		`delete from governance_body_members where body_id = $1`,
		`insert into governance_body_groups (tenant_id, body_id, group_id, voting)
			select tenant_id, $2::uuid, group_id, voting from governance_body_groups where body_id = $1
			on conflict (tenant_id, body_id, group_id) do update set voting = governance_body_groups.voting or excluded.voting`,
		`delete from governance_body_groups where body_id = $1`,
		// Sedute, finestre, prenotazioni (seguono la seduta), proposte e passi di approvazione.
		`update meetings set body_id = $2 where body_id = $1`,
		`update meeting_proposals set body_id = $2 where body_id = $1`,
		`update approval_step_assignees set body_id = $2 where body_id = $1`,
		`update approval_steps set approver_body_id = $2 where approver_body_id = $1`,
		// Responsabili della configurazione: quelli già titolari dell'organo scelto non si duplicano.
		`delete from role_assignments o where o.config_kind = 'governance_body' and o.config_key = $1::text and exists (select 1 from role_assignments x
			where x.tenant_id = o.tenant_id and x.role_id = o.role_id and x.config_kind = o.config_kind and x.config_key = $2::text and x.revoked_at is null
			and x.member_id is not distinct from o.member_id and x.group_id is not distinct from o.group_id and x.holder_unit_id is not distinct from o.holder_unit_id)`,
		`update role_assignments set config_key = $2::text where config_kind = 'governance_body' and config_key = $1::text`,
		// Le regole di «Chi approva» (e le loro versioni passate) che nominavano l'organo nominano quello scelto.
		`update approval_policies set rules = replace(rules::text, $1::text, $2::text)::jsonb where rules::text like '%' || $1::text || '%'`,
		`update approval_policy_versions set rules = replace(rules::text, $1::text, $2::text)::jsonb where rules::text like '%' || $1::text || '%'`,
	}
	for _, q := range steps {
		args := []any{from, into}
		if !strings.Contains(q, "$2") {
			args = args[:1]
		}
		if _, err := tx.Exec(ctx, q, args...); err != nil {
			return nil, err
		}
	}
	if res.Secretary {
		if _, err := tx.Exec(ctx, `update governance_bodies set secretary_id = $2 where id = $1`, into, a.sec); err != nil {
			return nil, err
		}
	}
	note := "Riunito in «" + b.name + "»."
	if _, err := tx.Exec(ctx, `update governance_bodies set archived = true,
		description = case when description = '' then $2 else description || E'\n' || $2 end where id = $1`, from, note); err != nil {
		return nil, err
	}
	// Il presidente dell'organo scelto è sempre membro votante (come alla creazione).
	if _, err := tx.Exec(ctx, `insert into governance_body_members (tenant_id, body_id, member_id, voting)
		select tenant_id, id, chair_id, true from governance_bodies where id = $1 and chair_id is not null
		on conflict (tenant_id, body_id, member_id) do update set voting = true`, into); err != nil {
		return nil, err
	}
	if err := audit.Append(ctx, tx, audit.Event{Action: "governance.body.merge", EntityType: "governance_body", EntityID: into,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP,
		Payload: map[string]any{"from": from, "from_name": a.name, "into_name": b.name, "members": res.Members, "groups": res.Groups,
			"meetings": res.Meetings, "bookings": res.Bookings, "proposals": res.Proposals, "open_steps": res.OpenSteps, "rules": res.Rules}}); err != nil {
		return nil, err
	}
	res.Applied = true
	return res, nil
}
