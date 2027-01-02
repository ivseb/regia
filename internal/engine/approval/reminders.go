package approval

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/approval/internal/policysql"
	"regia/internal/engine/notify"
	"regia/internal/platform/audit"
	"regia/internal/platform/calendar"
	"regia/internal/platform/db"
	"regia/internal/platform/rbac"
	"regia/internal/platform/telemetry"
)

// Approvazioni ferme: sollecito e scadenza.
//
// Prima una «Decisione in attesa» restava così per settimane: niente sollecito, niente scadenza.
//   - Scadenza: l'iter di «Chi approva» può dare alla decisione un termine in giorni lavorativi
//     (Policy.DueDays). All'apertura la richiesta ricorda la data (due_at), contata sul calendario
//     dell'organizzazione.
//   - Sollecito: chi può ritirare la richiesta (chi l'ha chiesta, il demand manager, il PMO, la
//     finanza per i budget) e chi amministra l'iter mandano un sollecito a chi deve decidere adesso.
//     Al massimo uno al giorno, perché un avviso ripetuto si smette di leggerlo.
//   - Escalation: il job del server, passata la scadenza, avvisa una volta sola chi deve decidere,
//     i suoi sostituti in servizio, chi ha chiesto l'approvazione e i responsabili dell'iter, che
//     possono riassegnare il passo (reassign.go).

// maxDueDays: la scadenza più lunga che si può dare a una decisione (tre mesi lavorativi).
const maxDueDays = 60

// RemindEvery è il tempo minimo fra due solleciti della stessa cosa.
const RemindEvery = 20 * time.Hour

// ErrRemindedRecently: il sollecito di oggi è già partito.
var ErrRemindedRecently = engine.InvalidCode("validation.approval.reminded_recently", "request", "la decisione è già stata sollecitata nelle ultime ore: riprova domani")

// setDue scrive la scadenza della richiesta se l'iter ne prevede una.
func setDue(ctx context.Context, tx pgx.Tx, requestID, policyID string) error {
	if policyID == "" {
		return nil
	}
	q := policysql.New(tx)
	days, err := q.PolicyDueDays(ctx, policyID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if days <= 0 {
		return nil
	}
	cal := calendar.Default
	if set, err := calendar.Load(ctx, tx); err == nil {
		cal = set.Default()
	}
	// Fino alla fine del giorno lavorativo di scadenza.
	due := cal.AddWorkdays(time.Now(), int(days)).AddDate(0, 0, 1)
	return q.SetRequestDue(ctx, policysql.SetRequestDueParams{ID: requestID, DueAt: &due})
}

// mayRemind: chi può ritirare la richiesta, o chi amministra l'iter.
func (s *Service) mayRemind(ctx context.Context, tx pgx.Tx, actor engine.Actor, w withdrawInfo) (bool, error) {
	if w.status != "pending" {
		return false, nil
	}
	if (w.requestedBy != "" && w.requestedBy == actor.MemberID) || actor.Has(permTenantAdmin) {
		return true, nil
	}
	if (w.subject == "budget" || w.subject == "budget_transfer") && actor.Has("finance.write") {
		return true, nil
	}
	if w.subject == SubjectCampaign && actor.Has(rbac.DemandCampaigns) {
		return true, nil
	}
	if w.elementID != "" && actor.MemberID != "" {
		ok, err := engine.HasRole(ctx, tx, w.elementID, actor.MemberID, withdrawRoles)
		if err != nil || ok {
			return ok, err
		}
	}
	// Documento controllato: sollecita anche il PM del progetto che il documento documenta.
	if w.subject == "kb_document" && w.elementID != "" {
		if ok, err := mayRemindAsProjectManager(ctx, tx, actor.MemberID, w.elementID); err != nil || ok {
			return ok, err
		}
	}
	row, err := policysql.New(tx).RequestAdminScope(ctx, w.id)
	if err != nil {
		return false, err
	}
	scope, err := engine.LoadConfigScope(ctx, tx, actor)
	if err != nil {
		return false, err
	}
	return CanAdministerIn(scope, actor, row.PolicyID, row.Stage, w.subject, row.TypeKey), nil
}

// activeAssignees sono chi decide i passi attivi della richiesta: persone, gruppi e organi.
func activeAssignees(ctx context.Context, tx pgx.Tx, requestID string) (members, groups, bodies []string, err error) {
	row, err := policysql.New(tx).ActiveAssignees(ctx, requestID)
	if err != nil {
		return nil, nil, nil, err
	}
	members, groups, bodies = row.Members, row.Groups, row.Bodies
	// I sostituti in servizio di chi decide ricevono l'avviso anche loro: possono decidere al suo posto.
	subs, err := policysql.New(tx).ActingSubstitutes(ctx, members)
	if err != nil {
		return nil, nil, nil, err
	}
	return append(members, subs...), groups, bodies, nil
}

// Remind manda il sollecito a chi deve decidere adesso.
func (s *Service) Remind(ctx context.Context, tx pgx.Tx, actor engine.Actor, requestID string) error {
	_, err := s.RemindWho(ctx, tx, actor, requestID)
	return err
}

// RemindWho è Remind e dice a chi è andato il sollecito («Sollecito mandato a 2 persone: …»).
func (s *Service) RemindWho(ctx context.Context, tx pgx.Tx, actor engine.Actor, requestID string) ([]string, error) {
	return s.remind(ctx, tx, actor, requestID, s.mayRemind)
}

// RemindAllowed è RemindWho per chi ha già controllato che l'attore può sollecitare: chi governa i progetti sollecita ciò che
// li tiene fermi anche se non ha chiesto lui l'approvazione.
func (s *Service) RemindAllowed(ctx context.Context, tx pgx.Tx, actor engine.Actor, requestID string) ([]string, error) {
	return s.remind(ctx, tx, actor, requestID, func(context.Context, pgx.Tx, engine.Actor, withdrawInfo) (bool, error) { return true, nil })
}

func (s *Service) remind(ctx context.Context, tx pgx.Tx, actor engine.Actor, requestID string, allowed func(context.Context, pgx.Tx, engine.Actor, withdrawInfo) (bool, error)) ([]string, error) {
	w, err := loadWithdraw(ctx, tx, requestID, true)
	if err != nil {
		return nil, err
	}
	if err := s.checkRequestVisible(ctx, tx, actor, w); err != nil {
		return nil, err
	}
	if w.status != "pending" {
		return nil, ErrNotPending
	}
	ok, err := allowed(ctx, tx, actor, w)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, engine.ErrForbidden
	}
	q := policysql.New(tx)
	last, err := q.LastReminder(ctx, w.id)
	if err != nil {
		return nil, err
	}
	if last != nil && time.Since(*last) < RemindEvery {
		return nil, ErrRemindedRecently
	}
	members, groups, bodies, err := activeAssignees(ctx, tx, w.id)
	if err != nil {
		return nil, err
	}
	if err := q.MarkReminded(ctx, w.id); err != nil {
		return nil, err
	}
	if _, err := notify.EmitPayload(ctx, tx, notify.Notice{Kind: notify.KindApproval, ElementID: w.elementID, ActorID: actor.MemberID,
		Members: members, Groups: groups, Bodies: bodies}, reminderNotice{Event: "reminder", RequestID: w.id, Stage: w.stage}); err != nil {
		return nil, err
	}
	if w.elementID != "" {
		if err := engine.AddActivity(ctx, tx, w.elementID, actor.MemberID, "approval", "reminded", requestStage{RequestID: w.id, Stage: w.stage}, nil); err != nil {
			return nil, err
		}
	}
	names, err := deciderNames(ctx, tx, members, groups, bodies)
	if err != nil {
		return nil, err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "approval.remind", EntityType: "approval_request", EntityID: w.id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, remindAudit{ElementID: w.elementID, Stage: w.stage}); err != nil {
		return nil, err
	}
	return names, nil
}

// checkRequestVisible (sollecito e ritiro) nasconde la richiesta (come inesistente) a chi non può leggere l'elemento, a meno che l'abbia chiesta lui.
func (s *Service) checkRequestVisible(ctx context.Context, tx pgx.Tx, actor engine.Actor, w withdrawInfo) error {
	if w.elementID != "" && !(w.requestedBy != "" && w.requestedBy == actor.MemberID) { // chi l'ha chiesta la vede
		if ok, err := s.eng.CanRead(ctx, tx, actor, w.elementID); err != nil || !ok {
			if err != nil {
				return err
			}
			return engine.ErrNotFound
		}
	}
	return nil
}

// fillRemind dice, per le richieste in attesa, se chi guarda può sollecitarle.
func (s *Service) fillRemind(ctx context.Context, tx pgx.Tx, actor engine.Actor, reqs []RequestView, subjects, requesters map[string]string, elementID string) error {
	for i := range reqs {
		if reqs[i].Status != "pending" {
			continue
		}
		if reqs[i].CanWithdraw {
			reqs[i].CanRemind = true
			continue
		}
		ok, err := s.mayRemind(ctx, tx, actor, withdrawInfo{id: reqs[i].ID, elementID: elementID, status: reqs[i].Status,
			subject: subjects[reqs[i].ID], stage: reqs[i].Stage, requestedBy: requesters[reqs[i].ID]})
		if err != nil {
			return err
		}
		reqs[i].CanRemind = ok
	}
	return s.fillWho(ctx, tx, reqs)
}

// RunDeadlines esegue il controllo delle scadenze a intervalli finché ctx non è chiuso.
func (s *Service) RunDeadlines(ctx context.Context, d *db.DB, interval time.Duration, log *slog.Logger) {
	if interval <= 0 {
		interval = 15 * time.Minute
	}
	run := func() {
		finish := telemetry.Job(ctx, "approval_deadlines")
		n, err := s.CheckDeadlines(ctx, d)
		finish(n, err)
		if err != nil {
			log.Warn("controllo delle scadenze delle approvazioni", "error", err)
		} else if n > 0 {
			log.Info("approvazioni scadute: escalation mandate", "requests", n)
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

// CheckDeadlines manda le escalation delle approvazioni scadute in tutti i tenant.
func (s *Service) CheckDeadlines(ctx context.Context, d *db.DB) (int, error) {
	// Solo l'elenco dei tenant passa dal ruolo di piattaforma; il resto gira sotto RLS.
	tenants, err := policysql.New(d.Owner).TenantsWithOverdue(ctx)
	if err != nil {
		return 0, err
	}
	total := 0
	var errs []error
	for _, t := range tenants {
		err := d.InTenant(ctx, t, db.TenantOpts{}, func(tx pgx.Tx) error {
			n, err := s.CheckDeadlinesTenant(ctx, tx)
			total += n
			return err
		})
		if err != nil {
			errs = append(errs, err)
		}
	}
	return total, errors.Join(errs...)
}

// CheckDeadlinesTenant manda le escalation nel tenant della transazione; restituisce quante.
func (s *Service) CheckDeadlinesTenant(ctx context.Context, tx pgx.Tx) (int, error) {
	q := policysql.New(tx)
	list, err := q.OverdueForEscalation(ctx)
	if err != nil {
		return 0, err
	}
	for _, l := range list {
		if err := q.MarkEscalated(ctx, l.ID); err != nil {
			return 0, err
		}
		// La scadenza era la fine del giorno: si mostra il giorno.
		due := l.DueAt.AddDate(0, 0, -1).Format("02/01/2006")
		members, groups, bodies, err := activeAssignees(ctx, tx, l.ID)
		if err != nil {
			return 0, err
		}
		if _, err := notify.EmitPayload(ctx, tx, notify.Notice{Kind: notify.KindApproval, ElementID: l.ElementID,
			Members: members, Groups: groups, Bodies: bodies}, overdueNotice{Event: "overdue", RequestID: l.ID, Stage: l.Stage, Due: due}); err != nil {
			return 0, err
		}
		waiting, err := q.PendingDeciderNames(ctx, l.ID)
		if err != nil {
			return 0, err
		}
		// Chi ha chiesto e i responsabili dell'iter (o dell'intera area delle approvazioni): persone, gruppi e chi
		// sta nelle unità a cui l'incarico è dato.
		owners, err := q.PolicyOwners(ctx, policysql.PolicyOwnersParams{Area: engine.AreaApprovals, Kind: engine.KindApprovalPolicy, Key: l.PolicyID})
		if err != nil {
			return 0, err
		}
		ownerMembers := owners.Members
		if l.RequestedBy != "" {
			ownerMembers = append(ownerMembers, l.RequestedBy)
		}
		if _, err := notify.EmitPayload(ctx, tx, notify.Notice{Kind: notify.KindApproval, ElementID: l.ElementID,
			Members: ownerMembers, Groups: owners.Groups, Exclude: members},
			escalationNotice{Event: "escalation", RequestID: l.ID, Stage: l.Stage, Due: due, Waiting: strings.TrimSpace(waiting)}); err != nil {
			return 0, err
		}
		if l.ElementID == "" {
			continue
		}
		if err := engine.AddActivity(ctx, tx, l.ElementID, "", "approval", "overdue", overdueActivity{RequestID: l.ID, Stage: l.Stage, Due: due}, nil); err != nil {
			return 0, err
		}
	}
	return len(list), nil
}
