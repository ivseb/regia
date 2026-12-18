package devsecops

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"regia/internal/engine"
	"regia/internal/platform/sqlval"
)

// Il titolare corrente resta quello di findings. Se cambia nelle azioni di
// gruppo il mandato precedente rimane consultabile, ma va riconfermato.
type HandoffInput struct {
	Revision int    `json:"revision"`
	Previous string `json:"previous"`
	Owner    string `json:"owner"`
	Backup   string `json:"backup"`
	Ticket   string `json:"ticket"`
	Change   string `json:"change"`
	Next     string `json:"next"`
}
type Handoff struct {
	HandoffInput
	OwnerName    string    `json:"owner_name"`
	BackupName   string    `json:"backup_name"`
	OwnerActive  bool      `json:"owner_active"`
	BackupActive bool      `json:"backup_active"`
	At           time.Time `json:"at"`
	By           string    `json:"by"`
}

func handoffs(ctx context.Context, tx pgx.Tx, items []VulnItem) (map[string]Handoff, error) {
	ids := make([]string, 0, len(items))
	for _, v := range items {
		ids = append(ids, v.ID)
	}
	rows, err := tx.Query(ctx, `select distinct on (h.finding_id) h.finding_id::text,h.revision,coalesce(h.owner_id::text,''),coalesce(h.backup_id::text,''),h.ticket,h.change_ref,h.next_action,
 coalesce(a.display_name,''),coalesce(b.display_name,''),coalesce(a.status='active',false),coalesce(b.status='active',false),h.decided_at,coalesce(m.display_name,'')
 from cve_handoffs h left join members a on h.tenant_id=a.tenant_id and h.owner_id=a.id
 left join members b on h.tenant_id=b.tenant_id and h.backup_id=b.id
 left join members m on h.tenant_id=m.tenant_id and h.decided_by=m.id
 where h.finding_id=any($1::uuid[]) order by h.finding_id,h.revision desc`, ids)
	if err != nil {
		return nil, err
	}
	out := map[string]Handoff{}
	var id string
	var h Handoff
	_, err = pgx.ForEachRow(rows, []any{&id, &h.Revision, &h.Owner, &h.Backup, &h.Ticket, &h.Change, &h.Next, &h.OwnerName, &h.BackupName, &h.OwnerActive, &h.BackupActive, &h.At, &h.By}, func() error { out[id] = h; return nil })
	return out, err
}

func validExternalRef(ref string) bool {
	if len(ref) > 500 || strings.ContainsAny(ref, "\r\n\t") {
		return false
	}
	if !strings.Contains(ref, "://") {
		return true
	}
	u, err := url.Parse(ref)
	return err == nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil && u.RawQuery == "" && u.Fragment == ""
}

func (s *Service) SetHandoff(ctx context.Context, tx pgx.Tx, a engine.Actor, id string, in HandoffInput) error {
	if !canAct(a) {
		return engine.ErrForbidden
	}
	in.Ticket, in.Change, in.Next = strings.TrimSpace(in.Ticket), strings.TrimSpace(in.Change), strings.TrimSpace(in.Next)
	if !validExternalRef(in.Ticket) || !validExternalRef(in.Change) || len(in.Next) < 5 || len(in.Next) > 500 {
		return engine.InvalidValue("next", "indica una prossima azione e riferimenti esterni senza parametri o credenziali")
	}
	var previous string
	err := tx.QueryRow(ctx, `select coalesce(assignee_id::text,'') from findings where id::text=$1 and stage in `+openStages+` and category='vulnerability' for update`, id).Scan(&previous)
	if err == pgx.ErrNoRows {
		return engine.ErrNotFound
	}
	if err != nil {
		return err
	}
	var rev, n int
	if err := tx.QueryRow(ctx, `select coalesce((select max(revision) from cve_handoffs where finding_id=$1),0),
 (select count(*) from members where id::text in ($2,$3) and status='active')`, id, in.Owner, in.Backup).Scan(&rev, &n); err != nil {
		return err
	}
	if n != 2 {
		return engine.InvalidValue("owner", "scegli un titolare e un sostituto diversi e attivi")
	}
	if rev != in.Revision || previous != in.Previous {
		return engine.InvalidValue("revision", "l'incarico è cambiato, ricarica la scheda prima di confermare")
	}
	_, err = tx.Exec(ctx, `insert into cve_handoffs(tenant_id,finding_id,revision,owner_id,backup_id,ticket,change_ref,next_action,decided_by,decided_at)
 values(app_tenant(),$1,$2,$3,$4,$5,$6,$7,$8,$9)`, id, rev+1, in.Owner, in.Backup, in.Ticket, in.Change, in.Next, sqlval.NullableTrim(a.MemberID), s.now())
	if err != nil {
		return err
	}
	note := fmt.Sprintf("Incarico %d · %s", rev+1, in.Next)
	if _, err := s.assign(ctx, tx, a, []string{id}, BulkInput{Assignee: in.Owner}, note); err != nil {
		return err
	}
	return auditEvent(ctx, tx, a, "devsecops.cve_handoff", "finding", id, map[string]any{"revision": rev + 1, "owner": in.Owner, "backup": in.Backup})
}
