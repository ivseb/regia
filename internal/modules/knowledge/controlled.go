package knowledge

import (
	"context"
	"errors"
	"log/slog"
	"regexp"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/notify"
	"regia/internal/modules/knowledge/internal/knowledgesql"
	"regia/internal/platform/audit"
	"regia/internal/platform/db"
	"regia/internal/platform/modules"
	"regia/internal/platform/rbac"
	"regia/internal/platform/telemetry"
)

// Documenti controllati (utili al GRC): la pagina segue il processo «Documento controllato»
// (Bozza → In revisione → Approvata → Obsoleta). L'invio in revisione apre una richiesta del
// motore delle approvazioni: prima decide un revisore, poi un approvatore; chi invia non
// decide. La versione approvata resta in vigore e leggibile mentre si scrive la successiva.
// Ogni documento può avere una revisione periodica (mesi): il promemoria parte 14 giorni
// prima della scadenza verso approvatori e responsabile della pagina.

// ControlInput rende una pagina documento controllato (o la riporta a pagina semplice).
type ControlInput struct {
	Controlled   bool     `json:"controlled"`
	ReviewMonths *int     `json:"review_months"`
	Reviewers    []string `json:"reviewers"` // id dei membri
	Approvers    []string `json:"approvers"`
}

// SetControl configura il documento controllato: processo, revisori, approvatori, revisione.
func (s *Service) SetControl(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, in ControlInput) (*PageView, error) {
	el, sp, k, err := s.loadPage(ctx, tx, actor, ref, true)
	if err != nil {
		return nil, err
	}
	if !sp.Rights.Write {
		return nil, engine.ErrForbidden
	}
	if err := validMonths(in.ReviewMonths); err != nil {
		return nil, err
	}
	if !in.Controlled {
		return s.dropControl(ctx, tx, actor, el, k)
	}
	if err := s.checkControlPeople(ctx, tx, actor, in); err != nil {
		return nil, err
	}
	q := knowledgesql.New(tx)
	if err := q.EnableControl(ctx, knowledgesql.EnableControlParams{PageID: el.ID, ReviewMonths: optInt32(in.ReviewMonths)}); err != nil {
		return nil, err
	}
	if el.ProcessVersionID == nil {
		if _, err := s.eng.StartProcess(ctx, tx, actor, el); err != nil {
			return nil, err
		}
	}
	if err := setPeople(ctx, tx, actor, el.ID, RoleReviewer, in.Reviewers); err != nil {
		return nil, err
	}
	if err := setPeople(ctx, tx, actor, el.ID, RoleApprover, in.Approvers); err != nil {
		return nil, err
	}
	if !k.controlled {
		if err := s.controlAudit(ctx, tx, actor, el.ID, true); err != nil {
			return nil, err
		}
	}
	return s.GetPage(ctx, tx, actor, el.ID)
}

// dropControl riporta il documento a pagina semplice, se non è già passato da revisione o approvazione.
func (s *Service) dropControl(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, k *kbRow) (*PageView, error) {
	if !k.controlled {
		return s.GetPage(ctx, tx, actor, el.ID)
	}
	if k.approvedVersion != nil || (el.StateCategory != "" && el.StateCategory != "todo") {
		return nil, engine.InvalidCode("validation.knowledge.controlled_locked", "controlled", "il documento è già stato in revisione o approvato: resta controllato (si può rendere obsoleto)")
	}
	if err := s.releaseControl(ctx, tx, el.ID); err != nil {
		return nil, err
	}
	if err := s.controlAudit(ctx, tx, actor, el.ID, false); err != nil {
		return nil, err
	}
	return s.GetPage(ctx, tx, actor, el.ID)
}

// checkControlPeople verifica separazione dei ruoli ed esistenza di revisori e approvatori prima di attivare il controllo.
func (s *Service) checkControlPeople(ctx context.Context, tx pgx.Tx, actor engine.Actor, in ControlInput) error {
	// Revisori e approvatori non devono poter leggere lo spazio: leggono solo la versione da decidere, attraverso il
	// passo (PageForApproval). Devono essere persone attive.
	rules, e := rbac.Governance(ctx, tx)
	if e != nil {
		return e
	}
	if rules.ControlledDocs && !engine.ActsAsAdmin(actor) {
		for _, id := range in.Reviewers {
			if slices.Contains(in.Approvers, id) {
				return engine.Invalid("approvers", "Scegli una persona diversa per la firma del documento controllato")
			}
		}
	}
	q := knowledgesql.New(tx)
	for _, list := range [][]string{in.Reviewers, in.Approvers} {
		for _, m := range list {
			ok, err := q.ActiveMemberExists(ctx, m)
			if err != nil {
				return err
			}
			if !ok {
				return engine.NotFound("reviewers", "", "revisore o approvatore inesistente")
			}
		}
	}
	return nil
}

// releaseControl riporta la pagina a documento semplice: toglie processo, fase e persone del ciclo di approvazione.
func (s *Service) releaseControl(ctx context.Context, tx pgx.Tx, pageID string) error {
	q := knowledgesql.New(tx)
	if err := q.ClearControl(ctx, pageID); err != nil {
		return err
	}
	if err := q.ResetElementProcess(ctx, pageID); err != nil {
		return err
	}
	return q.DeleteControlRoles(ctx, knowledgesql.DeleteControlRolesParams{ElementID: pageID, ReviewerKey: RoleReviewer, ApproverKey: RoleApprover})
}

func (s *Service) controlAudit(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, on bool) error {
	return audit.AppendPayload(ctx, tx, audit.Event{Action: "page.control", EntityType: TypePage, EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, struct {
		Controlled bool `json:"controlled"`
	}{on})
}

// setPeople allinea i titolari del ruolo alla lista (i nuovi ricevono la notifica del ruolo).
func setPeople(ctx context.Context, tx pgx.Tx, actor engine.Actor, pageID, role string, members []string) error {
	members = slices.Compact(slices.Sorted(slices.Values(members)))
	if err := knowledgesql.New(tx).DeleteRoleHoldersNotIn(ctx, knowledgesql.DeleteRoleHoldersNotInParams{ElementID: pageID, RoleKey: role, Members: members}); err != nil {
		return err
	}
	for _, m := range members {
		if m == "" {
			continue
		}
		if err := engine.SetStakeholder(ctx, tx, actor, pageID, role, m, "", false); err != nil {
			return err
		}
	}
	return nil
}

// memberCanRead: il membro può leggere lo spazio (ruolo sullo spazio, oppure spazio aperto e
// element.read nel tenant, oppure amministratore).
func memberCanRead(ctx context.Context, tx pgx.Tx, spaceID, memberID string) (bool, error) {
	if !uuidRe.MatchString(memberID) {
		return false, nil
	}
	return knowledgesql.New(tx).MemberCanRead(ctx, knowledgesql.MemberCanReadParams{SpaceID: spaceID, MemberID: memberID})
}

// ReviewDone registra la revisione periodica senza modifiche: la prossima scadenza si sposta
// di review_months. Lo fanno gli approvatori del documento o chi amministra lo spazio.
func (s *Service) ReviewDone(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref, note string) (*PageView, error) {
	el, sp, k, err := s.loadPage(ctx, tx, actor, ref, true)
	if err != nil {
		return nil, err
	}
	if !k.controlled || k.approvedVersion == nil || el.StateCategory != "done" || k.reviewMonths == nil {
		return nil, engine.InvalidCode("validation.knowledge.periodic_review_na", "page", "la revisione periodica si conferma su un documento controllato approvato con una periodicità")
	}
	ok, err := engine.HasRole(ctx, tx, el.ID, actor.MemberID, []string{RoleApprover})
	if err != nil {
		return nil, err
	}
	if !ok && !sp.Rights.Manage {
		return nil, engine.ErrForbidden
	}
	next, err := knowledgesql.New(tx).ScheduleNextReview(ctx, el.ID)
	if err != nil {
		return nil, err
	}
	nextReview := next.Format("2006-01-02")
	if err := engine.AddActivity(ctx, tx, el.ID, actor.MemberID, "page", "reviewed", struct {
		NextReview string `json:"next_review"`
		Note       string `json:"note"`
	}{nextReview, note}, nil); err != nil {
		return nil, err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "page.review", EntityType: TypePage, EntityID: el.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, struct {
		Version    int    `json:"version"`
		NextReview string `json:"next_review"`
	}{k.version, nextReview}); err != nil {
		return nil, err
	}
	return s.GetPage(ctx, tx, actor, el.ID)
}

var uuidRe = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// reminderDays: giorni di anticipo del promemoria di revisione periodica.
const reminderDays = 14

// RunReminders controlla le revisioni periodiche a intervalli finché ctx non è chiuso.
func (s *Service) RunReminders(ctx context.Context, d *db.DB, interval time.Duration, log *slog.Logger) {
	if interval <= 0 {
		interval = time.Hour
	}
	run := func() {
		finish := telemetry.Job(ctx, "knowledge_reminders")
		n, err := s.CheckReminders(ctx, d)
		finish(n, err)
		if err != nil {
			log.Warn("promemoria delle revisioni dei documenti", "errore", err)
		} else if n > 0 {
			log.Info("promemoria delle revisioni dei documenti inviati", "numero", n)
		}
	}
	run()
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			run()
		}
	}
}

// CheckReminders controlla tutti i tenant (solo l'elenco passa dal ruolo di piattaforma).
func (s *Service) CheckReminders(ctx context.Context, d *db.DB) (int, error) {
	tenants, err := knowledgesql.New(d.Owner).ActiveTenants(ctx)
	if err != nil {
		return 0, err
	}
	total := 0
	var errs []error
	for _, t := range tenants {
		err := d.InTenant(ctx, t, db.TenantOpts{}, func(tx pgx.Tx) error {
			n, err := s.CheckRemindersTenant(ctx, tx)
			total += n
			return err
		})
		if err != nil {
			errs = append(errs, err)
		}
	}
	return total, errors.Join(errs...)
}

// CheckRemindersTenant manda i promemoria del tenant della transazione: una volta per
// scadenza, agli approvatori e al responsabile della pagina (chi l'ha creata).
func (s *Service) CheckRemindersTenant(ctx context.Context, tx pgx.Tx) (int, error) {
	if off, err := modules.AllOff(ctx, tx, modules.Knowledge); err != nil || off {
		return 0, err
	}
	q := knowledgesql.New(tx)
	list, err := q.DueReviews(ctx, reminderDays)
	if err != nil {
		return 0, err
	}
	sent := 0
	today := time.Now().UTC().Truncate(24 * time.Hour)
	for _, it := range list {
		if err := s.remindReview(ctx, tx, q, it, today); err != nil {
			return sent, err
		}
		sent++
	}
	n, err := s.checkReadingReminders(ctx, tx)
	return sent + n, err
}

// remindReview avvisa approvatori e responsabile di una revisione in scadenza e ricorda di averlo fatto.
func (s *Service) remindReview(ctx context.Context, tx pgx.Tx, q *knowledgesql.Queries, it knowledgesql.DueReviewsRow, today time.Time) error {
	holders, err := q.ApproverHolders(ctx, knowledgesql.ApproverHoldersParams{ElementID: it.ElementID, RoleKey: RoleApprover})
	if err != nil {
		return err
	}
	var members, groups []string
	for _, h := range holders {
		if h.MemberID != "" {
			members = append(members, h.MemberID)
		}
		if h.GroupID != "" {
			groups = append(groups, h.GroupID)
		}
	}
	if owner := it.Owner; owner != "" {
		members = append(members, owner)
	}
	event := "review_due"
	if it.NextReview.Before(today) {
		event = "review_overdue"
	}
	if _, err := notify.EmitPayload(ctx, tx, notify.Notice{Kind: notify.KindDocument, ElementID: it.ElementID, Members: members, Groups: groups},
		struct {
			Event string `json:"event"`
			Due   string `json:"due"`
		}{event, it.NextReview.Format("2006-01-02")}); err != nil {
		return err
	}
	return q.MarkReminded(ctx, it.ElementID)
}
