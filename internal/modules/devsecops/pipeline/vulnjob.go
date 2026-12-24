package pipeline

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"regia/internal/modules/devsecops/internal/pipelinesql"
	"regia/internal/modules/devsecops/vulns"
	"regia/internal/platform/db"
	"regia/internal/platform/modules"
	"regia/internal/platform/telemetry"
)

// Job periodico delle vulnerabilità: ricalcola le scadenze (la criticità o l'esposizione di
// un'applicazione possono essere cambiate), chiude le eccezioni scadute e fa scattare i passi
// di escalation della politica. Un avviso parte una volta sola per vulnerabilità e per passo;
// se una vulnerabilità ha già superato più passi, parte solo l'ultimo. Le vulnerabilità di
// una stessa applicazione e di uno stesso team viaggiano in una sola notifica.

// VulnReport conta gli effetti di un giro del job.
type VulnReport struct {
	Recomputed        int `json:"recomputed"`
	ExpiredExceptions int `json:"expired_exceptions"`
	ExceptionNotices  int `json:"exception_notices"`
	Notifications     int `json:"notifications"`
	Findings          int `json:"findings"`
	NoRecipients      int `json:"no_recipients"`
	StatementsEnded   int `json:"statements_ended"`
	LateSteps         int `json:"late_steps"`
	ProtectionNotices int `json:"protection_notices"`
	// ConnectionNotices: applicazioni che hanno appena smesso di mandare dati.
	ConnectionNotices int `json:"connection_notices"`
	// OpenedNotices e UnapprovedNotices: applicazioni che un rilascio ha aperto a Internet, o messo in uso senza il via libera.
	OpenedNotices     int `json:"opened_notices"`
	UnapprovedNotices int `json:"unapproved_notices"`
	// Exploited: problemi che gli elenchi pubblici dicono da adesso usati in attacchi. ExploitedNotices: le applicazioni avvisate.
	Exploited        int `json:"exploited"`
	ExploitedNotices int `json:"exploited_notices"`
	// SecretNotices: le applicazioni avvisate perché nel loro codice c'è un segreto ancora valido.
	SecretNotices int `json:"secret_notices"`
	// Confirmed: richieste della sicurezza che un controllo ha chiuso o rimandato.
	Confirmed int `json:"confirmed"`
}

func (r *VulnReport) add(o VulnReport) {
	r.Recomputed += o.Recomputed
	r.ExpiredExceptions += o.ExpiredExceptions
	r.ExceptionNotices += o.ExceptionNotices
	r.Notifications += o.Notifications
	r.Findings += o.Findings
	r.NoRecipients += o.NoRecipients
	r.StatementsEnded += o.StatementsEnded
	r.LateSteps += o.LateSteps
	r.ProtectionNotices += o.ProtectionNotices
	r.ConnectionNotices += o.ConnectionNotices
	r.OpenedNotices += o.OpenedNotices
	r.UnapprovedNotices += o.UnapprovedNotices
	r.Exploited += o.Exploited
	r.ExploitedNotices += o.ExploitedNotices
	r.SecretNotices += o.SecretNotices
	r.Confirmed += o.Confirmed
}

func (r VulnReport) total() int {
	return r.Recomputed + r.ExpiredExceptions + r.ExceptionNotices + r.Notifications + r.StatementsEnded + r.LateSteps + r.ProtectionNotices + r.ConnectionNotices +
		r.OpenedNotices + r.UnapprovedNotices + r.Exploited + r.ExploitedNotices + r.SecretNotices + r.Confirmed
}

// RunVulnerabilities esegue il job a intervalli finché ctx non è chiuso.
func (s *Service) RunVulnerabilities(ctx context.Context, d *db.DB, interval time.Duration, log *slog.Logger) {
	if interval <= 0 {
		interval = 15 * time.Minute
	}
	run := func() {
		finish := telemetry.Job(ctx, "vulnerabilities")
		rep, err := s.CheckVulnerabilities(ctx, d)
		finish(rep.total(), err)
		if err != nil {
			log.Warn("scadenze e escalation delle vulnerabilità", "error", err)
		} else if rep.total() > 0 {
			log.Info("scadenze e escalation delle vulnerabilità", "recomputed", rep.Recomputed, "expired_exceptions", rep.ExpiredExceptions,
				"exception_notices", rep.ExceptionNotices, "notifications", rep.Notifications, "findings", rep.Findings, "no_recipients", rep.NoRecipients, "statements_ended", rep.StatementsEnded, "late_steps", rep.LateSteps, "protection_notices", rep.ProtectionNotices, "connection_notices", rep.ConnectionNotices,
				"opened_notices", rep.OpenedNotices, "unapproved_notices", rep.UnapprovedNotices, "exploited", rep.Exploited, "exploited_notices", rep.ExploitedNotices, "secret_notices", rep.SecretNotices, "confirmed", rep.Confirmed)
		}
	}
	if err := s.RealignUndeployed(ctx, d); err != nil {
		log.Warn("vulnerabilità dei servizi fuori produzione", "error", err)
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

// RealignUndeployed riallinea una volta, all'avvio, le vulnerabilità dei servizi che non sono in
// produzione: la versione seguita può essere cambiata con un aggiornamento di Regia (le versioni
// pubblicate non sono più «in produzione»), senza che sia arrivato nessun dato nuovo.
func (s *Service) RealignUndeployed(ctx context.Context, d *db.DB) error {
	pairs, err := pipelinesql.New(d.Owner).RealignCandidates(ctx)
	if err != nil {
		return err
	}
	byTenant := map[string][]string{}
	for _, p := range pairs {
		byTenant[p.TenantID] = append(byTenant[p.TenantID], p.ServiceID)
	}
	var errs []error
	for t, ids := range byTenant {
		errs = append(errs, d.InTenant(ctx, t, db.TenantOpts{}, func(tx pgx.Tx) error {
			for _, id := range ids {
				if err := s.RefreshFindings(ctx, tx, id); err != nil {
					return err
				}
			}
			return nil
		}))
	}
	return errors.Join(errs...)
}

// CheckVulnerabilities controlla tutti i tenant (l'elenco passa dal ruolo di piattaforma, il
// resto gira sotto RLS).
func (s *Service) CheckVulnerabilities(ctx context.Context, d *db.DB) (VulnReport, error) {
	tenants, err := pipelinesql.New(d.Owner).VulnerabilityTenants(ctx)
	if err != nil {
		return VulnReport{}, err
	}
	var total VulnReport
	var errs []error
	for _, t := range tenants {
		err := d.InTenant(ctx, t, db.TenantOpts{}, func(tx pgx.Tx) error {
			rep, err := s.CheckVulnerabilitiesTenant(ctx, tx)
			total.add(rep)
			return err
		})
		if err != nil {
			errs = append(errs, err)
		}
	}
	return total, errors.Join(errs...)
}

// CheckVulnerabilitiesTenant esegue il giro per un tenant.
func (s *Service) CheckVulnerabilitiesTenant(ctx context.Context, tx pgx.Tx) (VulnReport, error) {
	if off, err := modules.AllOff(ctx, tx, modules.Devsecops); err != nil || off {
		return VulnReport{}, err
	}
	var rep VulnReport
	pol, err := vulns.LoadVulnPolicy(ctx, tx)
	if err != nil {
		return rep, err
	}
	// Prima delle scadenze: un problema usato in attacchi può averne una più vicina.
	if rep.Exploited, err = s.MarkExploited(ctx, tx, pol, ""); err != nil {
		return rep, err
	}
	if rep.Recomputed, err = s.RecomputeDue(ctx, tx, pol, ""); err != nil {
		return rep, err
	}
	if rep.ExpiredExceptions, rep.ExceptionNotices, err = s.ExpireExceptions(ctx, tx, pol); err != nil {
		return rep, err
	}
	// Tappe dei piani di rimedio scadute e non fatte: un avviso al responsabile, una volta per tappa.
	if rep.LateSteps, err = s.NoticeLateSteps(ctx, tx); err != nil {
		return rep, err
	}
	// Protezioni la cui prova scade: chi fa sicurezza le riprova prima che le priorità risalgano.
	if rep.ProtectionNotices, err = s.Upstream.NoticeProtections(ctx, tx, pol.ExceptionNoticeDays); err != nil {
		return rep, err
	}
	// Applicazioni che hanno smesso di mandare dati e chiavi in scadenza: chi ne risponde lo sa prima di accorgersene.
	if rep.ConnectionNotices, err = s.Upstream.NoticeConnections(ctx, tx); err != nil {
		return rep, err
	}
	// Che cosa hanno appena cambiato i rilasci: applicazioni aperte a Internet e versioni in uso senza il via libera.
	if rep.OpenedNotices, err = s.Upstream.NoticeOpened(ctx, tx); err != nil {
		return rep, err
	}
	if rep.UnapprovedNotices, err = s.Upstream.NoticeUnapproved(ctx, tx); err != nil {
		return rep, err
	}
	// Dichiarazioni di triage scadute: i finding tornano da correggere (e ne ricalcola le scadenze).
	if _, rep.StatementsEnded, err = s.ApplyStatements(ctx, tx); err != nil {
		return rep, err
	}
	// Un'eccezione scaduta rimette in gioco delle vulnerabilità: scadenze da ricalcolare.
	if rep.ExpiredExceptions > 0 {
		n, err := s.RecomputeDue(ctx, tx, pol, "")
		if err != nil {
			return rep, err
		}
		rep.Recomputed += n
	}
	if err := s.escalate(ctx, tx, pol, &rep); err != nil {
		return rep, err
	}
	// Per ultimo: ciò che si dice ha già lo stadio e la scadenza giusti.
	if rep.ExploitedNotices, err = s.NoticeExploited(ctx, tx); err != nil {
		return rep, err
	}
	if rep.SecretNotices, err = s.NoticeValidSecrets(ctx, tx); err != nil {
		return rep, err
	}
	rep.Confirmed, err = s.Upstream.ConfirmActions(ctx, tx, "")
	return rep, err
}

type escGroup struct {
	app, team string
	ids       []string
	assignees []string
	critical  int
	high      int
	first     time.Time // la scadenza più vicina
	oldest    time.Time // la più vecchia già superata (zero se nessuna)
}

func (s *Service) escalate(ctx context.Context, tx pgx.Tx, pol vulns.VulnPolicy, rep *VulnReport) error {
	now := s.NowUTC()
	for idx := len(pol.Escalation) - 1; idx >= 0; idx-- {
		if err := s.escalateStep(ctx, tx, pol.Escalation[idx], idx, now, rep); err != nil {
			return err
		}
	}
	return nil
}

// escalateStep notifica, per ogni gruppo di vulnerabilità che ha raggiunto il passo, i destinatari del passo.
func (s *Service) escalateStep(ctx context.Context, tx pgx.Tx, st vulns.EscStep, idx int, now time.Time, rep *VulnReport) error {
	found, err := pipelinesql.New(tx).EscalationFindings(ctx, pipelinesql.EscalationFindingsParams{Level: int32(idx + 1), Days: int32(st.Days), Now: &now})
	if err != nil {
		return err
	}
	groups, order := groupEscalation(found, now)
	for _, k := range order {
		if err := s.escalateGroup(ctx, tx, st, idx, now, groups[k], rep); err != nil {
			return err
		}
	}
	return nil
}

// groupEscalation raggruppa le vulnerabilità per applicazione e team, nell'ordine in cui compaiono.
func groupEscalation(found []pipelinesql.EscalationFindingsRow, now time.Time) (map[[2]string]*escGroup, [][2]string) {
	groups := map[[2]string]*escGroup{}
	var order [][2]string
	for _, f := range found {
		id, app, team, assignee, sev, due := f.ID, f.ApplicationID, f.TeamID, f.AssigneeID, f.Severity, *f.DueAt
		k := [2]string{app, team}
		g := groups[k]
		if g == nil {
			g = &escGroup{app: app, team: team, first: due}
			groups[k] = g
			order = append(order, k)
		}
		g.ids = append(g.ids, id)
		if assignee != "" && !slices.Contains(g.assignees, assignee) {
			g.assignees = append(g.assignees, assignee)
		}
		switch sev {
		case "critical":
			g.critical++
		case "high":
			g.high++
		}
		if due.Before(g.first) {
			g.first = due
		}
		if due.Before(now) && (g.oldest.IsZero() || due.Before(g.oldest)) {
			g.oldest = due
		}
	}
	return groups, order
}

// escalateGroup registra il passaggio al livello e avvisa i destinatari di un gruppo.
func (s *Service) escalateGroup(ctx context.Context, tx pgx.Tx, st vulns.EscStep, idx int, now time.Time, g *escGroup, rep *VulnReport) error {
	q := pipelinesql.New(tx)
	if err := q.FindingsNoticeLevelSet(ctx, pipelinesql.FindingsNoticeLevelSetParams{Ids: g.ids, Level: int32(idx + 1)}); err != nil {
		return err
	}
	if err := q.EscalationEventsAdd(ctx, pipelinesql.EscalationEventsAddParams{Ids: g.ids, At: pgtype.Timestamptz{Time: now, Valid: true}, Note: st.Name}); err != nil {
		return err
	}
	members, groupIDs, err := s.escalationRecipients(ctx, tx, st, g)
	if err != nil {
		return err
	}
	rep.Findings += len(g.ids)
	if len(members) == 0 && len(groupIDs) == 0 {
		rep.NoRecipients++
		return nil
	}
	payload := map[string]any{"count": len(g.ids), "critical": g.critical, "high": g.high, "step": st.Name, "level": idx + 1}
	if st.Days < 0 {
		payload["event"] = "vuln_due_soon"
		payload["due"] = g.first.Format("02/01/2006")
	} else {
		payload["event"] = "vuln_overdue"
		payload["days"] = 0
		if !g.oldest.IsZero() {
			payload["days"] = int(now.Sub(g.oldest).Hours() / 24)
		}
	}
	if err := s.NotifyVuln(ctx, tx, g.app, "", members, groupIDs, payload); err != nil {
		return err
	}
	rep.Notifications++
	return nil
}

// escalationRecipients risolve i destinatari di un passo per un gruppo di vulnerabilità.
func (s *Service) escalationRecipients(ctx context.Context, tx pgx.Tx, st vulns.EscStep, g *escGroup) (members, groups []string, err error) {
	add := func(ids []string) {
		for _, id := range ids {
			if id != "" && !slices.Contains(members, id) {
				members = append(members, id)
			}
		}
	}
	q := pipelinesql.New(tx)
	addFrom := func(ids []string, err error) error {
		add(ids)
		return err
	}
	for _, to := range st.To {
		switch {
		case to == "assignee":
			add(g.assignees)
		case to == "team" && g.team != "":
			err = addFrom(q.EscalationTeamMembers(ctx, g.team))
		case to == "team_lead" && g.team != "":
			err = addFrom(q.EscalationTeamLead(ctx, g.team))
		case to == "unit_manager" && g.team != "":
			err = addFrom(q.EscalationUnitManager(ctx, g.team))
		case to == "parent_manager" && g.team != "":
			err = addFrom(q.EscalationParentManager(ctx, g.team))
		case strings.HasPrefix(to, "group:"):
			gid := strings.TrimPrefix(to, "group:")
			if !slices.Contains(groups, gid) {
				groups = append(groups, gid)
			}
		}
		if err != nil {
			return nil, nil, err
		}
	}
	return members, groups, nil
}
