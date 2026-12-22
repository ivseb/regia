package access

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/notify"
	"regia/internal/modules/access/internal/accesssql"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

// newItem è una voce fotografata al lancio.
type newItem struct {
	kind                                    string
	memberID, groupID, roleID, assignmentID *string
	applicationID, accountID                *string
	appRole, subject, target                string
	snapshot                                any      // una delle strutture *Snapshot di payloads.go, secondo il tipo di voce
	reviewerKeys                            []string // chiavi dei revisori scelti, in ordine (group:…, role:…, app:…, externals)
	chain                                   []string // responsabili dell'unità dell'incarico verso l'alto, dopo le chiavi
	owner                                   *string  // owner dell'applicazione (responsabile del team), dopo le chiavi
	reviewer                                *string
}

func strp(s string) *string { return &s }

func dormant(last *time.Time, now time.Time) bool {
	return last == nil || now.Sub(*last) > dormantDays*24*time.Hour
}

func hasPart(sc Scope, p string) bool {
	for _, x := range sc.Parts {
		if x == p {
			return true
		}
	}
	return false
}

// snapshotRegia fotografa ruoli, gruppi, ruoli dei gruppi ed esterni secondo il perimetro.
func (s *Service) snapshotRegia(ctx context.Context, tx pgx.Tx, c *Campaign) ([]newItem, error) {
	now := s.Now()
	out := []newItem{}
	sc := c.Scope
	steps := []struct {
		part string
		run  func(context.Context, *accesssql.Queries, *Campaign, time.Time) ([]newItem, error)
	}{{PartRoles, snapshotRoles}, {PartGroups, snapshotGroups}, {PartGroupRoles, snapshotGroupRoles}, {PartExternals, snapshotExternals}}
	for _, step := range steps {
		if !hasPart(sc, step.part) {
			continue
		}
		more, err := step.run(ctx, accesssql.New(tx), c, now)
		if err != nil {
			return nil, err
		}
		out = append(out, more...)
	}
	if hasPart(sc, PartUnitAssignments) {
		more, err := s.snapshotUnitAssignments(ctx, tx, c)
		if err != nil {
			return nil, err
		}
		out = append(out, more...)
	}
	return out, nil
}

func snapshotRoles(ctx context.Context, q *accesssql.Queries, c *Campaign, now time.Time) ([]newItem, error) {
	rows, err := q.SnapshotRoleAssignments(ctx, c.Scope.Roles)
	if err != nil {
		return nil, err
	}
	out := make([]newItem, 0, len(rows))
	for _, r := range rows {
		out = append(out, newItem{kind: "role", memberID: strp(r.MemberID), roleID: strp(r.RoleID), assignmentID: strp(r.AssignmentID),
			subject: r.DisplayName, target: r.RoleName, reviewerKeys: []string{"role:" + r.RoleID},
			snapshot: roleSnapshot{Email: r.Email, MemberType: r.MemberType, Origin: r.Origin, Status: r.Status, LastLoginAt: r.LastLoginAt,
				Dormant: dormant(r.LastLoginAt, now), Permissions: r.Permissions, Admin: isAdmin(r.Permissions), ExpiresAt: r.ExpiresAt}})
	}
	return out, nil
}

func snapshotGroups(ctx context.Context, q *accesssql.Queries, c *Campaign, now time.Time) ([]newItem, error) {
	rows, err := q.SnapshotGroupMembers(ctx, c.Scope.Groups)
	if err != nil {
		return nil, err
	}
	out := make([]newItem, 0, len(rows))
	for _, r := range rows {
		out = append(out, newItem{kind: "group", memberID: strp(r.MemberID), groupID: strp(r.GroupID), subject: r.DisplayName, target: r.GroupName,
			reviewerKeys: []string{"group:" + r.GroupID},
			snapshot: groupSnapshot{Email: r.Email, MemberType: r.MemberType, Origin: r.Origin, Status: r.Status, LastLoginAt: r.LastLoginAt,
				Dormant: dormant(r.LastLoginAt, now), IdPManaged: r.IdpManaged, Roles: r.Roles, ExpiresAt: r.ExpiresAt}})
	}
	return out, nil
}

func snapshotGroupRoles(ctx context.Context, q *accesssql.Queries, c *Campaign, _ time.Time) ([]newItem, error) {
	rows, err := q.SnapshotGroupRoles(ctx, accesssql.SnapshotGroupRolesParams{Groups: c.Scope.Groups, Roles: c.Scope.Roles})
	if err != nil {
		return nil, err
	}
	out := make([]newItem, 0, len(rows))
	for _, r := range rows {
		out = append(out, newItem{kind: "group_role", groupID: strp(r.GroupID), roleID: strp(r.RoleID), assignmentID: strp(r.AssignmentID),
			subject: r.GroupName, target: r.RoleName, reviewerKeys: []string{"group:" + r.GroupID, "role:" + r.RoleID},
			snapshot: groupRoleSnapshot{Permissions: r.Permissions, Admin: isAdmin(r.Permissions), SystemGroup: r.SystemGroup != nil && *r.SystemGroup,
				Members: r.Members, IdPManaged: r.IdpManaged, ExpiresAt: r.ExpiresAt}})
	}
	return out, nil
}

func snapshotExternals(ctx context.Context, q *accesssql.Queries, _ *Campaign, now time.Time) ([]newItem, error) {
	rows, err := q.SnapshotExternals(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]newItem, 0, len(rows))
	for _, r := range rows {
		out = append(out, newItem{kind: "membership", memberID: strp(r.MemberID), subject: r.DisplayName, target: "",
			reviewerKeys: []string{PartExternals},
			snapshot: membershipSnapshot{Email: r.Email, MemberType: r.MemberType, Origin: r.Origin, Status: r.Status, LastLoginAt: r.LastLoginAt,
				Dormant: dormant(r.LastLoginAt, now), AccessUntil: r.AccessUntil, StakeholderRoles: r.Stakes}})
	}
	return out, nil
}

func isAdmin(perms []string) bool {
	for _, p := range perms {
		if p == "*" || p == "tenant.admin" {
			return true
		}
	}
	return false
}

// snapshotApps fotografa i conti attivi delle applicazioni del perimetro: una voce per ruolo.
func (s *Service) snapshotApps(ctx context.Context, tx pgx.Tx, c *Campaign) ([]newItem, error) {
	now := s.Now()
	out := []newItem{}
	if len(c.Scope.Applications) == 0 {
		return nil, invalid("validation.access.no_applications", "scope", "scegli almeno un'applicazione")
	}
	q := accesssql.New(tx)
	for _, appID := range c.Scope.Applications {
		app, err := resolveApp(ctx, tx, appID)
		if err != nil {
			return nil, err
		}
		owner, err := q.AppOwnerManager(ctx, app.ID)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
		rows, err := q.SnapshotAppAccounts(ctx, app.ID)
		if err != nil {
			return nil, err
		}
		if len(rows) == 0 {
			// Params è la mappa dei parametri di traduzione dell'errore di convalida del nucleo.
			return nil, &engine.ValidationError{Code: "validation.access.no_accounts", Field: "scope",
				Msg: "l'applicazione " + app.Key + " non ha conti importati", Params: map[string]any{"application": app.Key}}
		}
		for _, r := range rows {
			out = append(out, appAccountItems(app, r, owner, now)...)
		}
	}
	return out, nil
}

// appAccountItems dà le voci di un conto: una per ruolo, o una sola se il conto non ha ruoli.
func appAccountItems(app *App, r accesssql.SnapshotAppAccountsRow, owner *string, now time.Time) []newItem {
	subject := r.DisplayName
	if subject == "" {
		subject = r.AccountKey
	}
	mstatus := "none"
	if r.MemberStatus != nil {
		mstatus = *r.MemberStatus
	}
	list := r.Roles
	if len(list) == 0 {
		list = []string{""}
	}
	out := make([]newItem, 0, len(list))
	for _, role := range list {
		target := app.Title
		if role != "" {
			target += " · " + role
		}
		out = append(out, newItem{kind: "app_role", applicationID: strp(app.ID), accountID: strp(r.ID), memberID: r.MemberID, appRole: role,
			subject: subject, target: target, reviewerKeys: []string{"app:" + app.ID}, owner: owner,
			snapshot: appRoleSnapshot{AccountKey: r.AccountKey, Email: r.Email, DisplayName: r.DisplayName, Privileged: r.Privileged,
				LastLoginAt: r.LastLoginAt, Dormant: dormant(r.LastLoginAt, now), MemberStatus: mstatus, MemberName: r.MemberName,
				ApplicationKey: app.Key, Application: app.Title, Roles: r.Roles}})
	}
	return out
}

// Launch fotografa le voci, assegna i revisori e apre la campagna.
func (s *Service) Launch(ctx context.Context, tx pgx.Tx, a engine.Actor, ref string) (*Campaign, error) {
	if !canManage(a) {
		return nil, engine.ErrForbidden
	}
	c, err := s.load(ctx, tx, a, ref, true)
	if err != nil {
		return nil, err
	}
	if c.Status != "draft" {
		return nil, invalid("access.not_draft", "status", "la campagna è già stata lanciata")
	}
	var items []newItem
	if c.Kind == KindRegia {
		if len(c.Scope.Parts) == 0 {
			return nil, invalid("validation.access.no_parts", "scope", "scegli che cosa rivedere")
		}
		items, err = s.snapshotRegia(ctx, tx, c)
	} else {
		items, err = s.snapshotApps(ctx, tx, c)
	}
	if err != nil {
		return nil, err
	}
	if len(items) == 0 {
		return nil, invalid("validation.access.empty", "scope", "nel perimetro non c'è nessun accesso da rivedere")
	}
	if len(items) > maxItems {
		return nil, invalid("validation.access.too_many", "scope", "troppe voci per una campagna: restringi il perimetro")
	}
	// Revisori attivi (i revisori scelti possono essere stati sospesi dopo).
	active := map[string]bool{}
	ids, err := accesssql.New(tx).ActiveMemberIDs(ctx)
	if err != nil {
		return nil, err
	}
	for _, id := range ids {
		active[id] = true
	}
	for i := range items {
		items[i].reviewer = pickReviewer(c, &items[i], a.MemberID, active)
	}
	if err := insertReviewItems(ctx, tx, c.ID, items); err != nil {
		return nil, err
	}
	if err := accesssql.New(tx).OpenCampaign(ctx, accesssql.OpenCampaignParams{ID: c.ID, LaunchedBy: sqlval.OptionalString(a.MemberID)}); err != nil {
		return nil, err
	}
	perReviewer := map[string]int{}
	for _, it := range items {
		if it.reviewer != nil {
			perReviewer[*it.reviewer]++
		}
	}
	for rid, n := range perReviewer {
		if rid == a.MemberID {
			continue // chi lancia sa già che cosa gli tocca
		}
		if err := s.notifyCampaign(ctx, tx, c, "review_assigned", []string{rid}, n); err != nil {
			return nil, err
		}
	}
	if err := audited(ctx, tx, a, "access.campaign.launch", c.ID, campaignLaunchedPayload{Items: len(items), Reviewers: len(perReviewer)}); err != nil {
		return nil, err
	}
	return s.load(ctx, tx, a, c.ID, false)
}

// insertReviewItems scrive in un solo invio le voci fotografate al lancio.
func insertReviewItems(ctx context.Context, tx pgx.Tx, campaignID string, items []newItem) error {
	rows := make([]accesssql.InsertReviewItemParams, 0, len(items))
	for _, it := range items {
		snapshot, err := json.Marshal(it.snapshot)
		if err != nil {
			return err
		}
		rows = append(rows, accesssql.InsertReviewItemParams{ID: db.NewID(), CampaignID: campaignID, Kind: it.kind, MemberID: it.memberID,
			GroupID: it.groupID, RoleID: it.roleID, AssignmentID: it.assignmentID, ApplicationID: it.applicationID, AccountID: it.accountID,
			AppRole: it.appRole, SubjectLabel: it.subject, TargetLabel: it.target, Snapshot: snapshot, ReviewerID: it.reviewer})
	}
	return accesssql.New(tx).InsertReviewItem(ctx, rows).Close()
}

// pickReviewer sceglie il revisore di una voce: i revisori scelti per la voce, poi l'owner
// dell'applicazione (per gli incarichi su unità, i responsabili dell'unità verso l'alto), poi il predefinito, poi chi lancia. Nessuno rivede sé stesso; senza
// candidati la voce resta senza revisore e la riassegna chi gestisce la campagna.
func pickReviewer(c *Campaign, it *newItem, launcher string, active map[string]bool) *string {
	cands := []string{}
	for _, k := range it.reviewerKeys {
		if v := c.Reviewers[k]; v != "" {
			cands = append(cands, v)
		}
	}
	cands = append(cands, it.chain...)
	if it.owner != nil {
		cands = append(cands, *it.owner)
	}
	if c.DefaultReviewer != nil {
		cands = append(cands, c.DefaultReviewer.ID)
	}
	if launcher != "" {
		cands = append(cands, launcher)
	}
	for _, cand := range cands {
		if !active[cand] || (it.memberID != nil && *it.memberID == cand) {
			continue
		}
		v := cand
		return &v
	}
	return nil
}

// notifyCampaign avvisa i destinatari di un evento della campagna (count: le voci che li riguardano).
func (s *Service) notifyCampaign(ctx context.Context, tx pgx.Tx, c *Campaign, event string, to []string, count int) error {
	_, err := notify.EmitDirectPayload(ctx, tx, notify.KindAccess, to, campaignNotice{Event: event, CampaignID: c.ID, Number: c.Number,
		Title: c.Title, Count: count, Due: c.DueOn})
	return err
}
