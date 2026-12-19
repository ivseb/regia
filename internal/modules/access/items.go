package access

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/platform/admin"
	"regia/internal/platform/sqlval"
)

// Item è una voce di una campagna.
type Item struct {
	ID            string         `json:"id"`
	Kind          string         `json:"kind"`
	MemberID      *string        `json:"member_id"`
	GroupID       *string        `json:"group_id"`
	RoleID        *string        `json:"role_id"`
	ApplicationID *string        `json:"application_id"`
	AccountID     *string        `json:"account_id"`
	AppRole       string         `json:"app_role"`
	Subject       string         `json:"subject"`
	Target        string         `json:"target"`
	Snapshot      map[string]any `json:"snapshot"`
	Reviewer      *Person        `json:"reviewer"`
	Decision      string         `json:"decision"`
	DecidedBy     *Person        `json:"decided_by"`
	DecidedAt     *time.Time     `json:"decided_at"`
	AutoDecided   bool           `json:"auto_decided"`
	Note          string         `json:"note"`
	Outcome       string         `json:"outcome"`
	OutcomeCode   string         `json:"outcome_code"`
	OutcomeNote   string         `json:"outcome_note"`
	OutcomeBy     *Person        `json:"outcome_by"`
	OutcomeAt     *time.Time     `json:"outcome_at"`
	// Campagna (per «Le mie revisioni», che mescola più campagne).
	CampaignNumber int    `json:"campaign_number"`
	CampaignTitle  string `json:"campaign_title"`
	CampaignStatus string `json:"campaign_status"`
	// CanDecide: chi legge può decidere la voce (revisore o gestore, mai sui propri accessi).
	CanDecide bool `json:"can_decide"`
}

const itemSelect = `
	select i.id, i.kind, i.member_id::text, i.group_id::text, i.role_id::text, i.application_id::text, i.account_id::text, i.app_role,
	       i.subject_label, i.target_label, i.snapshot, i.reviewer_id::text, rv.display_name, i.decision, i.decided_by::text, db.display_name,
	       i.decided_at, i.auto_decided, i.note, i.outcome, i.outcome_code, i.outcome_note, i.outcome_by::text, ob.display_name, i.outcome_at,
	       c.number, c.title, c.status
	from access_review_items i
	join access_campaigns c on c.tenant_id = i.tenant_id and c.id = i.campaign_id
	left join members rv on rv.tenant_id = i.tenant_id and rv.id = i.reviewer_id
	left join members db on db.tenant_id = i.tenant_id and db.id = i.decided_by
	left join members ob on ob.tenant_id = i.tenant_id and ob.id = i.outcome_by`

func scanItems(rows pgx.Rows, a engine.Actor) ([]Item, error) {
	defer rows.Close()
	out := []Item{}
	for rows.Next() {
		var it Item
		var rvID, rvName, dbID, dbName, obID, obName *string
		if err := rows.Scan(&it.ID, &it.Kind, &it.MemberID, &it.GroupID, &it.RoleID, &it.ApplicationID, &it.AccountID, &it.AppRole,
			&it.Subject, &it.Target, &it.Snapshot, &rvID, &rvName, &it.Decision, &dbID, &dbName, &it.DecidedAt, &it.AutoDecided, &it.Note,
			&it.Outcome, &it.OutcomeCode, &it.OutcomeNote, &obID, &obName, &it.OutcomeAt, &it.CampaignNumber, &it.CampaignTitle, &it.CampaignStatus); err != nil {
			return nil, err
		}
		it.Reviewer, it.DecidedBy, it.OutcomeBy = person(rvID, rvName), person(dbID, dbName), person(obID, obName)
		self := it.MemberID != nil && *it.MemberID == a.MemberID
		mine := rvID != nil && *rvID == a.MemberID
		it.CanDecide = it.CampaignStatus == "open" && (!self || engine.ActsAsAdmin(a)) && (mine || canManage(a)) && decisionOpen(it.Outcome)
		if it.Snapshot == nil {
			it.Snapshot = map[string]any{}
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

// decisionOpen: la decisione si cambia finché la revoca non ha avuto effetto.
func decisionOpen(outcome string) bool {
	return outcome == "none" || outcome == "to_apply" || outcome == "failed"
}

// ItemFilter filtra le voci di una campagna.
type ItemFilter struct {
	Reviewer string // id del revisore, "none" = senza revisore
	Decision string
	Outcome  string
	Kind     string
	Q        string
}

// Items elenca le voci: tutte a chi gestisce, audita o segue la conformità, le proprie a un revisore.
func (s *Service) Items(ctx context.Context, tx pgx.Tx, a engine.Actor, ref string, f ItemFilter) ([]Item, error) {
	c, err := s.load(ctx, tx, a, ref, false)
	if err != nil {
		return nil, err
	}
	where := []string{"i.campaign_id = $1"}
	args := []any{c.ID}
	add := func(cond string, v any) {
		args = append(args, v)
		where = append(where, strings.ReplaceAll(cond, "?", "$"+itoa(len(args))))
	}
	if !CanSeeCampaigns(a) {
		add("i.reviewer_id = ?::uuid", sqlval.Nullable(a.MemberID))
	}
	switch {
	case f.Reviewer == "none":
		where = append(where, "i.reviewer_id is null")
	case validID(f.Reviewer):
		add("i.reviewer_id = ?::uuid", f.Reviewer)
	}
	if f.Decision != "" {
		add("i.decision = ?", f.Decision)
	}
	switch f.Outcome {
	case "":
	case "open":
		where = append(where, "i.outcome in ('to_apply', 'idp_todo', 'app_requested', 'failed')")
	default:
		add("i.outcome = ?", f.Outcome)
	}
	if f.Kind != "" {
		add("i.kind = ?", f.Kind)
	}
	if q := strings.TrimSpace(f.Q); q != "" {
		add("(i.subject_label ilike ? or i.target_label ilike ? or i.snapshot->>'email' ilike ? or i.snapshot->>'account_key' ilike ?)",
			"%"+likeEscape(q)+"%")
	}
	rows, err := tx.Query(ctx, itemSelect+" where "+strings.Join(where, " and ")+
		" order by (i.decision <> 'pending'), lower(i.subject_label), lower(i.target_label) limit 5000", args...)
	if err != nil {
		return nil, err
	}
	return scanItems(rows, a)
}

func itoa(n int) string { return strconv.Itoa(n) }

func likeEscape(s string) string {
	return strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`).Replace(s)
}

// Mine sono le voci da decidere di chi legge, nelle campagne aperte.
func (s *Service) Mine(ctx context.Context, tx pgx.Tx, a engine.Actor) ([]Item, error) {
	rows, err := tx.Query(ctx, itemSelect+` where i.reviewer_id = $1::uuid and c.status = 'open'
		and (i.decision = 'pending' or i.outcome in ('to_apply', 'failed'))
		order by c.due_on nulls last, c.number, lower(i.subject_label), lower(i.target_label) limit 5000`, sqlval.Nullable(a.MemberID))
	if err != nil {
		return nil, err
	}
	return scanItems(rows, a)
}

// itemRow è una voce letta per modificarla.
type itemRow struct {
	ID, Kind                                string
	MemberID, GroupID, RoleID, AssignmentID *string
	ApplicationID, AccountID                *string
	AppRole                                 string
	ReviewerID                              *string
	Decision, Outcome                       string
}

func lockItems(ctx context.Context, tx pgx.Tx, campaignID string, ids []string) ([]itemRow, error) {
	clean := []string{}
	for _, id := range ids {
		if validID(id) {
			clean = append(clean, id)
		}
	}
	if len(clean) == 0 || len(clean) > 5000 {
		return nil, invalid("validation.access.items", "ids", "scegli fra 1 e 5000 voci")
	}
	rows, err := tx.Query(ctx, `select id::text, kind, member_id::text, group_id::text, role_id::text, assignment_id::text, application_id::text,
		account_id::text, app_role, reviewer_id::text, decision, outcome
		from access_review_items where campaign_id = $1 and id = any($2::uuid[]) order by id for update`, campaignID, dedupe(clean))
	if err != nil {
		return nil, err
	}
	out := []itemRow{}
	var r itemRow
	_, err = pgx.ForEachRow(rows, []any{&r.ID, &r.Kind, &r.MemberID, &r.GroupID, &r.RoleID, &r.AssignmentID, &r.ApplicationID,
		&r.AccountID, &r.AppRole, &r.ReviewerID, &r.Decision, &r.Outcome}, func() error { out = append(out, r); return nil })
	if err != nil {
		return nil, err
	}
	if len(out) != len(dedupe(clean)) {
		return nil, engine.ErrNotFound
	}
	return out, nil
}

// DecideInput è la decisione su una o più voci.
type DecideInput struct {
	IDs      []string `json:"ids"`
	Decision string   `json:"decision"` // keep | revoke
	Note     string   `json:"note"`
}

// Result riassume l'esito di un'operazione sulle voci.
type Result struct {
	Updated  int            `json:"updated"`
	Outcomes map[string]int `json:"outcomes"`
}

// Decide registra la decisione del revisore (o di chi gestisce la campagna) e, per le revoche,
// la applica subito se si può.
func (s *Service) Decide(ctx context.Context, tx pgx.Tx, a engine.Actor, ref string, in DecideInput) (*Result, error) {
	if in.Decision != "keep" && in.Decision != "revoke" {
		return nil, invalid("validation.access.decision", "decision", "decisione: keep o revoke")
	}
	note := strings.TrimSpace(in.Note)
	if in.Decision == "revoke" && note == "" {
		return nil, invalid("validation.access.note_required", "note", "spiega perché revochi")
	}
	if len(note) > 2000 {
		return nil, engine.TooLong("note", 2000, "nota troppo lunga")
	}
	c, err := s.load(ctx, tx, a, ref, true)
	if err != nil {
		return nil, err
	}
	if c.Status != "open" {
		return nil, invalid("access.not_open", "status", "si decide solo nelle campagne aperte")
	}
	rows, err := lockItems(ctx, tx, c.ID, in.IDs)
	if err != nil {
		return nil, err
	}
	res := &Result{Outcomes: map[string]int{}}
	for _, it := range rows {
		if it.MemberID != nil && *it.MemberID == a.MemberID {
			if !engine.ActsAsAdmin(a) {
				return nil, invalid("access.self_review", "ids", "non puoi rivedere i tuoi accessi")
			}
			// Chi amministra l'organizzazione rivede d'ufficio anche i propri accessi, con la motivazione
			// (engine/by_admin.go): l'audit lo segna per chi controlla la campagna.
			if err := engine.RecordByAdmin(ctx, tx, a, engine.ByAdmin{Action: "access.self_review", InPlaceOf: "un altro revisore",
				Reason: note, NeedReason: true, Extra: map[string]any{"campaign": c.ID, "item": it.ID, "decision": in.Decision}}); err != nil {
				return nil, err
			}
		}
		if !canManage(a) && (it.ReviewerID == nil || *it.ReviewerID != a.MemberID) {
			return nil, engine.ErrForbidden
		}
		if !decisionOpen(it.Outcome) {
			return nil, invalid("access.already_applied", "ids", "la revoca ha già avuto effetto: la decisione non si cambia")
		}
		if _, err := tx.Exec(ctx, `update access_review_items set decision = $2, note = $3, decided_by = $4, decided_at = now(), auto_decided = false,
			outcome = 'none', outcome_code = '' where id = $1`, it.ID, in.Decision, note, sqlval.Nullable(a.MemberID)); err != nil {
			return nil, err
		}
		outcome := "none"
		if in.Decision == "revoke" {
			if outcome, err = s.applyRevoke(ctx, tx, a, c, it); err != nil {
				return nil, err
			}
		}
		res.Updated++
		res.Outcomes[outcome]++
	}
	if err := audited(ctx, tx, a, "access.item.decide", c.ID, map[string]any{"decision": in.Decision, "items": res.Updated, "outcomes": res.Outcomes}); err != nil {
		return nil, err
	}
	if n := res.Outcomes["to_apply"]; n > 0 && c.LaunchedBy != nil && c.LaunchedBy.ID != a.MemberID {
		if err := s.notifyCampaign(ctx, tx, c, "revoke_to_apply", []string{c.LaunchedBy.ID}, n); err != nil {
			return nil, err
		}
	}
	return res, nil
}

// applyRevoke applica la revoca di una voce, con i permessi di a, e ne registra l'esito.
func (s *Service) applyRevoke(ctx context.Context, tx pgx.Tx, a engine.Actor, c *Campaign, it itemRow) (string, error) {
	via := map[string]any{"via": "access_review", "campaign": c.ID, "item": it.ID}
	aa := adminActor(a)
	outcome, code := "applied", ""
	var err error
	kind := it.Kind
	if it.MemberID != nil && *it.MemberID == a.MemberID && it.Kind != "app_role" && !engine.ActsAsAdmin(a) {
		// Nessuno toglie a sé stesso un accesso dentro una revisione: lo applica un altro gestore.
		outcome, code, kind = "to_apply", "access.self_review", ""
	}
	switch kind {
	case "role", "group_role":
		err = admin.RevokeAssignment(ctx, tx, aa, sqlval.Deref(it.AssignmentID), via)
	case "unit_assignment":
		err = revokeUnitAssignment(ctx, tx, a, it.ID, sqlval.Deref(it.AssignmentID))
	case "group":
		var managed bool
		if it.GroupID != nil {
			if managed, err = admin.GroupIdPManaged(ctx, tx, *it.GroupID); err != nil {
				return "", err
			}
		}
		if managed {
			outcome = "idp_todo"
		} else {
			err = admin.RemoveFromGroup(ctx, tx, aa, sqlval.Deref(it.GroupID), sqlval.Deref(it.MemberID), via)
		}
	case "membership":
		err = admin.SuspendForReview(ctx, tx, aa, sqlval.Deref(it.MemberID), via)
	case "app_role":
		outcome = "app_requested"
		if it.ApplicationID != nil {
			key := ""
			_ = tx.QueryRow(ctx, "select account_key from app_accounts where id = $1", it.AccountID).Scan(&key)
			if _, err := tx.Exec(ctx, `insert into app_account_events (tenant_id, application_id, account_id, account_key, item_id, event, roles, actor_member_id)
				values (app_tenant(), $1, $2, $3, $4, 'revoke_requested', $5, $6)`, *it.ApplicationID, it.AccountID, key, it.ID,
				rolesOf(it.AppRole), sqlval.Nullable(a.MemberID)); err != nil {
				return "", err
			}
		}
	}
	if err != nil {
		ae, ok := admin.IsAdminError(err)
		if !ok {
			return "", err
		}
		code = ae.Code
		switch ae.Code {
		case admin.ErrGone.Code:
			outcome = "gone"
		case "admin.escalation", "admin.self":
			outcome = "to_apply"
		case "group.idp_managed":
			outcome, code = "idp_todo", ""
		default:
			outcome = "failed"
		}
	}
	byActor := outcome == "applied" || outcome == "gone"
	if _, err := tx.Exec(ctx, `update access_review_items set outcome = $2, outcome_code = $3,
		outcome_by = case when $5 then $4::uuid end, outcome_at = case when $5 then now() end where id = $1`,
		it.ID, outcome, code, sqlval.Nullable(a.MemberID), byActor); err != nil {
		return "", err
	}
	return outcome, nil
}

func rolesOf(r string) []string {
	if r == "" {
		return []string{}
	}
	return []string{r}
}

// IDsInput sceglie delle voci.
type IDsInput struct {
	IDs        []string `json:"ids"`
	Note       string   `json:"note"`
	ReviewerID string   `json:"reviewer_id"`
}

// Apply riprova, con i permessi di chi gestisce la campagna, le revoche rimaste da applicare.
// Vale anche a campagna chiusa: le revoche decise seguono il loro corso.
func (s *Service) Apply(ctx context.Context, tx pgx.Tx, a engine.Actor, ref string, in IDsInput) (*Result, error) {
	if !canManage(a) {
		return nil, engine.ErrForbidden
	}
	c, err := s.load(ctx, tx, a, ref, true)
	if err != nil {
		return nil, err
	}
	if c.Status == "draft" {
		return nil, invalid("access.not_open", "status", "la campagna non è stata lanciata")
	}
	rows, err := lockItems(ctx, tx, c.ID, in.IDs)
	if err != nil {
		return nil, err
	}
	res := &Result{Outcomes: map[string]int{}}
	for _, it := range rows {
		if it.Decision != "revoke" || (it.Outcome != "to_apply" && it.Outcome != "failed") {
			continue
		}
		if it.MemberID != nil && *it.MemberID == a.MemberID && !engine.ActsAsAdmin(a) {
			continue
		}
		outcome, err := s.applyRevoke(ctx, tx, a, c, it)
		if err != nil {
			return nil, err
		}
		res.Updated++
		res.Outcomes[outcome]++
	}
	return res, audited(ctx, tx, a, "access.item.apply", c.ID, map[string]any{"items": res.Updated, "outcomes": res.Outcomes})
}

// Resolve segna eseguite, con una nota, le revoche fuori da Regia: nell'IdP (idp_todo) o
// nell'applicazione (app_requested). Lo fa chi gestisce la campagna o il revisore della voce.
func (s *Service) Resolve(ctx context.Context, tx pgx.Tx, a engine.Actor, ref string, in IDsInput) (*Result, error) {
	note := strings.TrimSpace(in.Note)
	if note == "" {
		return nil, invalid("validation.access.note_required", "note", "scrivi dove e come è stata eseguita la revoca")
	}
	if len(note) > 2000 {
		return nil, engine.TooLong("note", 2000, "nota troppo lunga")
	}
	c, err := s.load(ctx, tx, a, ref, true)
	if err != nil {
		return nil, err
	}
	rows, err := lockItems(ctx, tx, c.ID, in.IDs)
	if err != nil {
		return nil, err
	}
	res := &Result{Outcomes: map[string]int{}}
	for _, it := range rows {
		if !canManage(a) && (it.ReviewerID == nil || *it.ReviewerID != a.MemberID) {
			return nil, engine.ErrForbidden
		}
		var to string
		switch it.Outcome {
		case "idp_todo":
			to = "idp_done"
		case "app_requested":
			to = "manual_done"
		default:
			continue
		}
		if _, err := tx.Exec(ctx, `update access_review_items set outcome = $2, outcome_code = 'manual', outcome_note = $3, outcome_by = $4, outcome_at = now()
			where id = $1`, it.ID, to, note, sqlval.Nullable(a.MemberID)); err != nil {
			return nil, err
		}
		if to == "manual_done" && it.ApplicationID != nil {
			if _, err := tx.Exec(ctx, `insert into app_account_events (tenant_id, application_id, account_id, account_key, item_id, event, roles, actor_member_id, note)
				select app_tenant(), $1, $2, coalesce((select account_key from app_accounts where id = $2), ''), $3, 'revoke_done', $4, $5, $6`,
				*it.ApplicationID, it.AccountID, it.ID, rolesOf(it.AppRole), sqlval.Nullable(a.MemberID), note); err != nil {
				return nil, err
			}
		}
		res.Updated++
		res.Outcomes[to]++
	}
	return res, audited(ctx, tx, a, "access.item.resolve", c.ID, map[string]any{"items": res.Updated, "outcomes": res.Outcomes})
}

// Reassign cambia il revisore delle voci ancora da decidere (chi gestisce la campagna).
func (s *Service) Reassign(ctx context.Context, tx pgx.Tx, a engine.Actor, ref string, in IDsInput) (*Result, error) {
	if !canManage(a) {
		return nil, engine.ErrForbidden
	}
	if err := activeMember(ctx, tx, in.ReviewerID, "reviewer_id"); err != nil {
		return nil, err
	}
	c, err := s.load(ctx, tx, a, ref, true)
	if err != nil {
		return nil, err
	}
	if c.Status != "open" {
		return nil, invalid("access.not_open", "status", "si riassegna solo nelle campagne aperte")
	}
	rows, err := lockItems(ctx, tx, c.ID, in.IDs)
	if err != nil {
		return nil, err
	}
	res := &Result{Outcomes: map[string]int{}}
	for _, it := range rows {
		// Chi amministra può affidarsi anche i propri accessi: li rivede d'ufficio (Decide).
		if it.MemberID != nil && *it.MemberID == in.ReviewerID && !(engine.ActsAsAdmin(a) && in.ReviewerID == a.MemberID) {
			return nil, invalid("access.self_review", "reviewer_id", "nessuno rivede i propri accessi")
		}
		if it.Decision != "pending" {
			continue
		}
		if _, err := tx.Exec(ctx, `update access_review_items set reviewer_id = $2, reminded_at = now() where id = $1`, it.ID, in.ReviewerID); err != nil {
			return nil, err
		}
		res.Updated++
	}
	if res.Updated > 0 && in.ReviewerID != a.MemberID {
		if err := s.notifyCampaign(ctx, tx, c, "review_assigned", []string{in.ReviewerID}, res.Updated); err != nil {
			return nil, err
		}
	}
	return res, audited(ctx, tx, a, "access.item.reassign", c.ID, map[string]any{"items": res.Updated, "reviewer": in.ReviewerID})
}
