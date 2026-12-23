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
	"regia/internal/modules/sectest/internal/sectestsql"
	"regia/internal/platform/audit"
	"regia/internal/platform/clip"
	"regia/internal/platform/db"
	"regia/internal/platform/modules"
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
	rows, err := sectestsql.New(tx).CadenceRows(ctx)
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		c.Cadence = append(c.Cadence, CadenceRow{Kind: r.Kind, Criticality: r.Criticality, Months: int(r.Months)})
	}
	return c, nil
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
		if tpl, err = cleanChecklistTemplate(*in.ChecklistTemplate); err != nil {
			return nil, err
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
	q := sectestsql.New(tx)
	if err := q.SaveSettings(ctx, sectestsql.SaveSettingsParams{ChecklistTemplate: raw, DueDaysBefore: int32(due), NoticeDays: int32(notice)}); err != nil {
		return nil, err
	}
	if in.Cadence != nil {
		if err := saveCadence(ctx, q, *in.Cadence); err != nil {
			return nil, err
		}
	}
	if err := audit.Append(ctx, tx, audit.Event{Action: "sectest.config", EntityType: "sectest_settings",
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}); err != nil {
		return nil, err
	}
	return s.Config(ctx, tx, actor)
}

// cleanChecklistTemplate ripulisce le voci per tipo di test e rifiuta tipi sconosciuti o troppe voci.
func cleanChecklistTemplate(in map[string][]string) (map[string][]string, error) {
	tpl := map[string][]string{}
	for k, items := range in {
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
	return tpl, nil
}

// saveCadence valida tutte le righe prima di sostituire la cadenza, così un errore non lascia la tabella a metà.
func saveCadence(ctx context.Context, q *sectestsql.Queries, rows []CadenceRow) error {
	for _, r := range rows {
		if !slices.Contains(Kinds, r.Kind) || !slices.Contains(criticalities, r.Criticality) {
			return engine.InvalidCode("validation.sectest.cadence", "cadence", "tipo di test o criticità non validi")
		}
		if r.Months < 0 || r.Months > 120 {
			return engine.OutOfRange("cadence", 0, 120, "i mesi vanno da 0 a 120")
		}
	}
	if err := q.ClearCadence(ctx); err != nil {
		return err
	}
	for _, r := range rows {
		if err := q.SaveCadence(ctx, sectestsql.SaveCadenceParams{Kind: r.Kind, Criticality: r.Criticality, Months: int32(r.Months)}); err != nil {
			return err
		}
	}
	return nil
}

// DueItem è la scadenza di un tipo di test su un'applicazione.
type DueItem struct {
	Application Ref       `json:"application"`
	Criticality string    `json:"criticality"`
	Kind        string    `json:"kind"`
	Months      int       `json:"months"`
	Last        *LastTest `json:"last_test"`
	DueOn       *string   `json:"due_on"`
	DaysLeft    *int      `json:"days_left"`
	// Status: overdue, due_soon, never_done o ok.
	Status string `json:"status"`
	Booked *Ref   `json:"booked"` // un test già richiesto o in corso per l'applicazione
}

// LastTest è l'ultimo test concluso di un tipo su un'applicazione.
type LastTest struct {
	Key         string `json:"key"`
	ConcludedAt string `json:"concluded_at"`
	Outcome     string `json:"outcome"`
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
	rows, err := sectestsql.New(tx).DueRows(ctx, sectestsql.DueRowsParams{AppID: appID, Kind: kind})
	if err != nil {
		return nil, err
	}
	today := s.today()
	var out []DueItem
	for _, r := range rows {
		out = append(out, s.dueItem(r, today, within))
	}
	return out, nil
}

// dueItem calcola lo stato della scadenza di un tipo di test su un'applicazione.
func (s *Service) dueItem(r sectestsql.DueRowsRow, today time.Time, within int) DueItem {
	d := DueItem{Application: Ref{ID: r.ID, Key: r.Ref, Code: r.Code, Title: r.Title}, Kind: r.Kind, Months: int(r.Months), Criticality: sqlval.Deref(r.Criticality)}
	if r.BookedID != nil {
		d.Booked = &Ref{ID: *r.BookedID, Key: *r.BookedRef, Title: *r.BookedTitle}
	}
	if r.LastRef == nil || r.LastConcludedAt == nil {
		d.Status = DueNever
		return d
	}
	c := r.LastConcludedAt.In(rome())
	d.Last = &LastTest{Key: *r.LastRef, ConcludedAt: c.Format(time.DateOnly), Outcome: sqlval.Deref(r.LastOutcome)}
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
	return d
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
	booked, err := sectestsql.New(tx).AlreadyBooked(ctx, sectestsql.AlreadyBookedParams{Kind: in.Kind, ApplicationID: app.id})
	if err != nil {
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
	tenants, err := sectestsql.New(d.Owner).CadenceTenants(ctx)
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
	if off, err := modules.AllOff(ctx, tx, modules.Devsecops); err != nil || off {
		return CadenceReport{}, err
	}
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
		inserted, err := sectestsql.New(tx).RecordNotice(ctx, sectestsql.RecordNoticeParams{ApplicationID: it.Application.ID, Kind: it.Kind, DueOn: *it.DueOn})
		if err != nil {
			return rep, err
		}
		if inserted == 0 {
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
		if _, err := notify.EmitPayload(ctx, tx, notify.Notice{Kind: notify.KindVulnerability, ElementID: it.Application.ID, Members: members},
			cadenceNotice{Event: event, Kind: it.Kind, Due: *it.DueOn}); err != nil {
			return rep, err
		}
		rep.Notices++
	}
	return rep, nil
}

// recipients: il referente del team proprietario dell'applicazione e chi fa sicurezza (devsecops.vuln).
func (s *Service) recipients(ctx context.Context, tx pgx.Tx, appID string) ([]string, error) {
	return sectestsql.New(tx).NoticeRecipients(ctx, appID)
}

// cadenceNotice è il contenuto dell'avviso di scadenza al responsabile dell'applicazione.
type cadenceNotice struct {
	Event string `json:"event"`
	Kind  string `json:"kind"`
	Due   string `json:"due"`
}
