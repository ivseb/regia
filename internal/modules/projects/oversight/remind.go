package oversight

import (
	"context"
	"slices"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/engine/notify"
	"regia/internal/modules/projects/core"
	"regia/internal/modules/projects/internal/oversightsql"
	"regia/internal/platform/audit"
	"regia/internal/platform/sqlval"
)

// chaseNotice è l'avviso di chi governa a chi deve muoversi.
type chaseNotice struct {
	Event   string `json:"event"`
	Kind    string `json:"kind"`
	What    string `json:"what"`
	Project string `json:"project"`
	Days    string `json:"days"`
	Limit   string `json:"limit"`
}

type chaseAudit struct {
	Kind string `json:"kind"`
	Item string `json:"item"`
	Days int    `json:"days"`
}

// RemindWait sollecita chi è in ritardo su un'attesa della pagina. Una cosa ancora nei termini non si sollecita, e fra due
// solleciti della stessa passa almeno un giorno.
func (s *Service) RemindWait(ctx context.Context, tx pgx.Tx, actor engine.Actor, kind, id string) error {
	if !mayAct(actor) {
		return engine.ErrForbidden
	}
	// Prima di leggere le righe: il registro si scrive in coda a una catena che prende un blocco suo.
	if err := audit.LockChain(ctx, tx); err != nil {
		return err
	}
	records, err := s.openRecords(ctx, tx, actor)
	if err != nil {
		return err
	}
	c := newClock(ctx, tx, time.Now())
	for _, r := range records {
		for _, w := range r.waits(c) {
			if w.Kind != kind || w.ID != id {
				continue
			}
			if w.Late == 0 {
				return engine.InvalidCode("validation.wait_not_late", "id", "non è in ritardo: si sollecita dal giorno dopo la scadenza")
			}
			return s.chase(ctx, tx, actor, r, w)
		}
	}
	return engine.ErrNotFound
}

func (s *Service) chase(ctx context.Context, tx pgx.Tx, actor engine.Actor, r *record, w Wait) error {
	if w.Kind == "approval" {
		_, err := s.Ap.RemindAllowed(ctx, tx, actor, w.ID)
		return err
	}
	waits := []Wait{w}
	if err := markReminded(ctx, tx, waits, []*record{r}); err != nil {
		return err
	}
	if waits[0].Reminded {
		return approval.ErrRemindedRecently
	}
	n, err := r.recipients(ctx, tx, w)
	if err != nil {
		return err
	}
	if len(n.Members)+len(n.Groups) == 0 {
		return engine.InvalidCode("validation.wait_nobody", "id", "nessuno ha questo ruolo sul progetto: assegnalo prima di sollecitare")
	}
	n.Kind, n.ElementID, n.ActorID = notify.KindSLA, w.ID, actor.MemberID
	notice := chaseNotice{Event: "chased", Kind: w.Kind, What: w.What, Project: r.el.Title, Days: strconv.Itoa(w.Days), Limit: strconv.Itoa(w.Limit)}
	if _, err := notify.EmitPayload(ctx, tx, n, notice); err != nil {
		return err
	}
	if err := engine.AddActivity(ctx, tx, w.ID, actor.MemberID, "sla", "chased", notice, nil); err != nil {
		return err
	}
	return audit.AppendPayload(ctx, tx, audit.Event{Action: "projects.oversight.remind", EntityType: core.TypeProject, EntityID: r.el.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, chaseAudit{Kind: w.Kind, Item: w.ID, Days: w.Days})
}

// recipients sono le persone e i gruppi da sollecitare.
func (r *record) recipients(ctx context.Context, tx pgx.Tx, w Wait) (notify.Notice, error) {
	q := oversightsql.New(tx)
	var n notify.Notice
	if w.Kind == "review" {
		members, err := q.TeamMembers(ctx, w.ID)
		n.Members = members
		return n, err
	}
	element, roles := w.ID, compileRoles
	if w.Kind == "passage" || (w.Coordinator && !slices.ContainsFunc(r.reviews, func(x oversightsql.ReviewsRow) bool { return x.ID == w.ID && len(x.Compilers) > 0 })) {
		element, roles = r.el.ID, r.planners
		if !w.Coordinator && r.next != nil {
			roles = r.next.Transition.Roles
		}
	}
	rows, err := q.RoleHolders(ctx, oversightsql.RoleHoldersParams{ElementID: element, Roles: roles})
	for _, x := range rows {
		n.Members, n.Groups = append(n.Members, sqlval.Deref(x.MemberID)), append(n.Groups, sqlval.Deref(x.GroupID))
	}
	return n, err
}

// markReminded segna le attese già sollecitate da poco.
func markReminded(ctx context.Context, tx pgx.Tx, waits []Wait, records []*record) error {
	since := time.Now().Add(-approval.RemindEvery)
	asked := map[string]bool{}
	for _, r := range records {
		for _, a := range r.approvals {
			if a.RemindedAt != nil && a.RemindedAt.After(since) {
				asked[a.ID] = true
			}
		}
	}
	ids := make([]string, 0, len(waits))
	for _, w := range waits {
		if w.Kind != "approval" {
			ids = append(ids, w.ID)
		}
	}
	rows, err := oversightsql.New(tx).RecentReminders(ctx, oversightsql.RecentRemindersParams{ElementIds: ids, Since: since})
	if err != nil {
		return err
	}
	for _, id := range rows {
		asked[id] = true
	}
	for i := range waits {
		waits[i].Reminded = asked[waits[i].ID]
	}
	return nil
}
