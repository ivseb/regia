package sectest

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/notify"
	"regia/internal/platform/audit"
	"regia/internal/platform/clip"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
	"regia/internal/platform/telemetry"
)

// Ripetizione periodica: per ogni tipo di test e criticità dell'applicazione c'è un numero di mesi (0 = non si
// ripete). La prossima scadenza di un'applicazione è l'ultimo test concluso del tipo più i mesi.

var criticalities = []string{"low", "medium", "high", "critical"}

// CadenceRow è un valore della tabella della ripetizione.
type CadenceRow struct {
	Kind        string `json:"kind"`
	Criticality string `json:"criticality"`
	Months      int    `json:"months"`
}

// Config è la configurazione del modulo.
type Config struct {
	ChecklistTemplate map[string][]string `json:"checklist_template"`
	DueDaysBefore     int                 `json:"due_days_before"`
	NoticeDays        int                 `json:"notice_days"`
	Cadence           []CadenceRow        `json:"cadence"`
	Kinds             []string            `json:"kinds"`
	Criticalities     []string            `json:"criticalities"`
}

// ConfigInput cambia la configurazione: i campi assenti non cambiano; la cadenza si sostituisce per intero.
type ConfigInput struct {
	ChecklistTemplate *map[string][]string `json:"checklist_template"`
	DueDaysBefore     *int                 `json:"due_days_before"`
	NoticeDays        *int                 `json:"notice_days"`
	Cadence           *[]CadenceRow        `json:"cadence"`
}

// Config legge la configurazione (lista di partenza, anticipo delle scadenze, preavviso, cadenza).
func (s *Service) Config(ctx context.Context, tx pgx.Tx, actor engine.Actor) (*Config, error) {
	if !canRead(actor) {
		return nil, engine.ErrForbidden
	}
	tpl, due, notice, err := s.settings(ctx, tx)
	if err != nil {
		return nil, err
	}
	c := &Config{ChecklistTemplate: tpl, DueDaysBefore: due, NoticeDays: notice, Cadence: []CadenceRow{}, Kinds: Kinds, Criticalities: criticalities}
	rows, err := tx.Query(ctx, `select kind, criticality, months from sectest_cadence order by kind, array_position(array['low','medium','high','critical'], criticality)`)
	if err != nil {
		return nil, err
	}
	c.Cadence, err = pgx.CollectRows(rows, pgx.RowToStructByPos[CadenceRow])
	if c.Cadence == nil {
		c.Cadence = []CadenceRow{}
	}
	return c, err
}

// SaveConfig salva la configurazione.
func (s *Service) SaveConfig(ctx context.Context, tx pgx.Tx, actor engine.Actor, in ConfigInput) (*Config, error) {
	if !canConfigure(actor) {
		return nil, engine.ErrForbidden
	}
	if err := s.ensureType(ctx, tx, actor); err != nil {
		return nil, err
	}
	tpl, due, notice, err := s.settings(ctx, tx)
	if err != nil {
		return nil, err
	}
	if in.ChecklistTemplate != nil {
		tpl = map[string][]string{}
		for k, items := range *in.ChecklistTemplate {
			if !slices.Contains(Kinds, k) {
				return nil, engine.InvalidCode("validation.sectest.kind", "checklist_template", "il tipo di test è pentest, dast, code_review o audit")
			}
			clean := []string{}
			for _, it := range items {
				if it = strings.TrimSpace(it); it != "" {
					clean = append(clean, clip.Runes(it, 500))
				}
			}
			if len(clean) > 50 {
				return nil, engine.TooLong("checklist_template", 50, "al massimo 50 voci per tipo")
			}
			tpl[k] = clean
		}
	}
	if in.DueDaysBefore != nil {
		if *in.DueDaysBefore < 0 || *in.DueDaysBefore > 120 {
			return nil, engine.OutOfRange("due_days_before", 0, 120, "l'anticipo va da 0 a 120 giorni")
		}
		due = *in.DueDaysBefore
	}
	if in.NoticeDays != nil {
		if *in.NoticeDays < 0 || *in.NoticeDays > 365 {
			return nil, engine.OutOfRange("notice_days", 0, 365, "il preavviso va da 0 a 365 giorni")
		}
		notice = *in.NoticeDays
	}
	raw, _ := json.Marshal(tpl)
	if _, err := tx.Exec(ctx, `insert into sectest_settings (tenant_id, checklist_template, due_days_before, notice_days) values (app_tenant(), $1, $2, $3)
		on conflict (tenant_id) do update set checklist_template = excluded.checklist_template, due_days_before = excluded.due_days_before,
		  notice_days = excluded.notice_days, updated_at = now()`, raw, due, notice); err != nil {
		return nil, err
	}
	if in.Cadence != nil {
		for _, r := range *in.Cadence {
			if !slices.Contains(Kinds, r.Kind) || !slices.Contains(criticalities, r.Criticality) {
				return nil, engine.InvalidCode("validation.sectest.cadence", "cadence", "tipo di test o criticità non validi")
			}
			if r.Months < 0 || r.Months > 120 {
				return nil, engine.OutOfRange("cadence", 0, 120, "i mesi vanno da 0 a 120")
			}
		}
		if _, err := tx.Exec(ctx, `delete from sectest_cadence`); err != nil {
			return nil, err
		}
		for _, r := range *in.Cadence {
			if _, err := tx.Exec(ctx, `insert into sectest_cadence (tenant_id, kind, criticality, months) values (app_tenant(), $1, $2, $3)
				on conflict (tenant_id, kind, criticality) do update set months = excluded.months`, r.Kind, r.Criticality, r.Months); err != nil {
				return nil, err
			}
		}
	}
	if err := audit.Append(ctx, tx, audit.Event{Action: "sectest.config", EntityType: "sectest_settings",
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}); err != nil {
		return nil, err
	}
	return s.Config(ctx, tx, actor)
}

// DueItem è la scadenza di un tipo di test su un'applicazione.
type DueItem struct {
	Application Ref    `json:"application"`
	Criticality string `json:"criticality"`
	Kind        string `json:"kind"`
	Months      int    `json:"months"`
	Last        *struct {
		Key         string `json:"key"`
		ConcludedAt string `json:"concluded_at"`
		Outcome     string `json:"outcome"`
	} `json:"last_test"`
	DueOn    *string `json:"due_on"`
	DaysLeft *int    `json:"days_left"`
	// Status: overdue, due_soon, never_done o ok.
	Status string `json:"status"`
	Booked *Ref   `json:"booked"` // un test già richiesto o in corso per l'applicazione
}

// Stati della scadenza.
const (
	DueOverdue = "overdue"
	DueSoon    = "due_soon"
	DueNever   = "never_done"
	DueOK      = "ok"
)

// dueRows calcola la scadenza di ogni applicazione per ogni tipo con una ripetizione configurata.
func (s *Service) dueRows(ctx context.Context, tx pgx.Tx, appID, kind string, within int) ([]DueItem, error) {
	rows, err := tx.Query(ctx, `select e.id::text, e.ref, coalesce(a.code, ''), e.title, a.criticality, c.kind, c.months,
			lt.ref, lt.concluded_at, lt.outcome, bk.id::text, bk.ref, bk.title
		from ext_application a
		join elements e on e.tenant_id = a.tenant_id and e.id = a.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
		join sectest_cadence c on c.tenant_id = a.tenant_id and c.criticality = a.criticality and c.months > 0
		left join lateral (select t.ref, x.concluded_at, x.outcome from ext_security_test x
			join elements t on t.tenant_id = x.tenant_id and t.id = x.element_id and t.deleted_at is null
			where x.tenant_id = a.tenant_id and x.kind = c.kind and a.element_id = any(x.application_ids) and x.stage = 'concluded'
			order by x.concluded_at desc limit 1) lt on true
		left join lateral (select t.id, t.ref, t.title from ext_security_test x
			join elements t on t.tenant_id = x.tenant_id and t.id = x.element_id and t.deleted_at is null
			where x.tenant_id = a.tenant_id and x.kind = c.kind and a.element_id = any(x.application_ids) and x.stage in ('requested','preparing','planned','running')
			order by t.number desc limit 1) bk on true
		where coalesce(a.lifecycle, '') <> 'retired' and ($1 = '' or a.element_id::text = $1) and ($2 = '' or c.kind = $2)
		order by e.ref, c.kind`, appID, kind)
	if err != nil {
		return nil, err
	}
	today := s.today()
	var out []DueItem
	for rows.Next() {
		var d DueItem
		var crit *string
		var lastKey, lastOutcome, bkID, bkKey, bkTitle *string
		var lastAt *time.Time
		if err := rows.Scan(&d.Application.ID, &d.Application.Key, &d.Application.Code, &d.Application.Title, &crit, &d.Kind, &d.Months,
			&lastKey, &lastAt, &lastOutcome, &bkID, &bkKey, &bkTitle); err != nil {
			rows.Close()
			return nil, err
		}
		if crit != nil {
			d.Criticality = *crit
		}
		if bkID != nil {
			d.Booked = &Ref{ID: *bkID, Key: *bkKey, Title: *bkTitle}
		}
		if lastKey == nil || lastAt == nil {
			d.Status = DueNever
		} else {
			c := lastAt.In(rome())
			d.Last = &struct {
				Key         string `json:"key"`
				ConcludedAt string `json:"concluded_at"`
				Outcome     string `json:"outcome"`
			}{Key: *lastKey, ConcludedAt: c.Format(time.DateOnly), Outcome: sqlval.Deref(lastOutcome)}
			due := time.Date(c.Year(), c.Month(), c.Day(), 0, 0, 0, 0, time.UTC).AddDate(0, d.Months, 0)
			ds := due.Format(time.DateOnly)
			left := int(due.Sub(today).Hours() / 24)
			d.DueOn, d.DaysLeft = &ds, &left
			switch {
			case left < 0:
				d.Status = DueOverdue
			case left <= within:
				d.Status = DueSoon
			default:
				d.Status = DueOK
			}
		}
		out = append(out, d)
	}
	rows.Close()
	return out, rows.Err()
}

// Due elenca le applicazioni con un test scaduto, in scadenza entro within giorni o mai fatto, i più urgenti per primi.
func (s *Service) Due(ctx context.Context, tx pgx.Tx, actor engine.Actor, within int, kind string) ([]DueItem, error) {
	if !canRead(actor) {
		return nil, engine.ErrForbidden
	}
	if within < 0 || within > 3650 {
		within = 60
	}
	if kind != "" && !slices.Contains(Kinds, kind) {
		return nil, engine.InvalidCode("validation.sectest.kind", "kind", "il tipo di test è pentest, dast, code_review o audit")
	}
	all, err := s.dueRows(ctx, tx, "", kind, within)
	if err != nil {
		return nil, err
	}
	out := []DueItem{}
	for _, d := range all {
		if d.Status != DueOK {
			out = append(out, d)
		}
	}
	rank := func(d DueItem) int {
		switch d.Status {
		case DueNever:
			return -1 << 20
		}
		return *d.DaysLeft
	}
	slices.SortStableFunc(out, func(a, b DueItem) int { return rank(a) - rank(b) })
	return out, nil
}

// BookInput prenota un test per un'applicazione dall'elenco delle scadenze.
type BookInput struct {
	Application string `json:"application"`
	Kind        string `json:"kind"`
	Project     string `json:"project"`
}

// Book crea il test in «Richiesto», già compilato con l'applicazione e il tipo.
func (s *Service) Book(ctx context.Context, tx pgx.Tx, actor engine.Actor, in BookInput) (*View, error) {
	if !canManage(actor) {
		return nil, engine.ErrForbidden
	}
	if !slices.Contains(Kinds, in.Kind) {
		return nil, engine.InvalidCode("validation.sectest.kind", "kind", "il tipo di test è pentest, dast, code_review o audit")
	}
	app, err := resolveApp(ctx, tx, in.Application)
	if err != nil {
		return nil, err
	}
	var booked bool
	if err := tx.QueryRow(ctx, `select exists (select 1 from ext_security_test where kind = $1 and $2::uuid = any(application_ids)
		and stage in ('requested','preparing','planned','running'))`, in.Kind, app.id).Scan(&booked); err != nil {
		return nil, err
	}
	if booked {
		return nil, engine.InvalidCode("validation.sectest.already_booked", "application", "per questa applicazione c'è già un test di questo tipo in corso")
	}
	return s.Create(ctx, tx, actor, CreateInput{Kind: in.Kind, Applications: []string{app.id}, Project: in.Project})
}

// CadenceReport conta gli effetti di un giro del job.
type CadenceReport struct {
	Notices      int `json:"notices"`
	NoRecipients int `json:"no_recipients"`
}

// RunCadence esegue il giro ogni giorno finché ctx non è chiuso.
func (s *Service) RunCadence(ctx context.Context, d *db.DB, interval time.Duration, log *slog.Logger) {
	if interval <= 0 {
		interval = 24 * time.Hour
	}
	run := func() {
		finish := telemetry.Job(ctx, "security_cadence")
		rep, err := s.CheckCadence(ctx, d)
		finish(rep.Notices, err)
		if err != nil {
			log.Warn("scadenze dei test di sicurezza", "error", err)
		} else if rep.Notices > 0 {
			log.Info("scadenze dei test di sicurezza", "notices", rep.Notices, "no_recipients", rep.NoRecipients)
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

// CheckCadence controlla tutti i tenant che hanno una ripetizione configurata.
func (s *Service) CheckCadence(ctx context.Context, d *db.DB) (CadenceReport, error) {
	rows, err := d.Owner.Query(ctx, `select distinct tenant_id::text from sectest_cadence where months > 0`)
	if err != nil {
		return CadenceReport{}, err
	}
	tenants, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return CadenceReport{}, err
	}
	var total CadenceReport
	var errs []error
	for _, t := range tenants {
		errs = append(errs, d.InTenant(ctx, t, db.TenantOpts{}, func(tx pgx.Tx) error {
			rep, err := s.CheckCadenceTenant(ctx, tx)
			total.Notices += rep.Notices
			total.NoRecipients += rep.NoRecipients
			return err
		}))
	}
	return total, errors.Join(errs...)
}

// CheckCadenceTenant avvisa, una volta sola per applicazione, tipo e scadenza, il responsabile dell'applicazione e il
// gruppo sicurezza quando la scadenza è entro il preavviso (o già passata) e nessun test è stato prenotato.
func (s *Service) CheckCadenceTenant(ctx context.Context, tx pgx.Tx) (CadenceReport, error) {
	var rep CadenceReport
	_, _, notice, err := s.settings(ctx, tx)
	if err != nil {
		return rep, err
	}
	items, err := s.dueRows(ctx, tx, "", "", notice)
	if err != nil {
		return rep, err
	}
	for _, it := range items {
		if it.DueOn == nil || it.Booked != nil || (it.Status != DueOverdue && it.Status != DueSoon) {
			continue
		}
		tag, err := tx.Exec(ctx, `insert into sectest_notices (tenant_id, application_element_id, kind, due_on) values (app_tenant(), $1, $2, $3) on conflict do nothing`,
			it.Application.ID, it.Kind, *it.DueOn)
		if err != nil {
			return rep, err
		}
		if tag.RowsAffected() == 0 {
			continue
		}
		members, err := s.recipients(ctx, tx, it.Application.ID)
		if err != nil {
			return rep, err
		}
		if len(members) == 0 {
			rep.NoRecipients++
			continue
		}
		event := "sectest_due_" + it.Kind
		if it.Status == DueOverdue {
			event = "sectest_overdue_" + it.Kind
		}
		if _, err := notify.Emit(ctx, tx, notify.Notice{Kind: notify.KindVulnerability, ElementID: it.Application.ID, Members: members,
			Payload: map[string]any{"event": event, "kind": it.Kind, "due": *it.DueOn}}); err != nil {
			return rep, err
		}
		rep.Notices++
	}
	return rep, nil
}

// recipients: il referente del team proprietario dell'applicazione e chi fa sicurezza (devsecops.vuln).
func (s *Service) recipients(ctx context.Context, tx pgx.Tx, appID string) ([]string, error) {
	rows, err := tx.Query(ctx, `
		select t.manager_id::text from ext_application a join org_units t on t.tenant_id = a.tenant_id and t.id = a.owner_team_id
			where a.element_id = $1 and t.manager_id is not null
		union
		select m.id::text from members m where m.status = 'active' and exists (select 1 from role_assignments ra join roles r on r.tenant_id = ra.tenant_id and r.id = ra.role_id
			where ra.space_id is null and ra.element_id is null and ra.unit_id is null and ra.discovery_id is null and ra.config_kind is null and 'devsecops.vuln' = any(r.permissions) and (ra.member_id = m.id or ra.group_id in (select member_groups(m.id))))`, appID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}
