package status

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/notify"
	"regia/internal/modules/report/core"
	"regia/internal/modules/report/internal/reportsql"
	"regia/internal/platform/audit"
	"regia/internal/platform/sqlval"
)

// Input è la modifica di una bozza: solo i campi presenti cambiano.
type Input struct {
	Version     int            `json:"version"`
	PeriodStart *string        `json:"period_start"`
	PeriodEnd   *string        `json:"period_end"`
	Overall     *string        `json:"overall"`
	Schedule    *string        `json:"schedule"`
	Cost        *string        `json:"cost"`
	Scope       *string        `json:"scope"`
	Risk        *string        `json:"risk"`
	Sections    *core.Sections `json:"sections"`
}

func validRAG(field string, v *string) error {
	if v != nil {
		if _, ok := ragRank[*v]; !ok {
			return engine.InvalidValue(field, "semaforo non valido (green, amber, red)")
		}
	}
	return nil
}

// lockDraft legge e blocca la bozza per la scrittura.
func (s *Service) lockDraft(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) (*core.Report, error) {
	r, err := s.Get(ctx, tx, actor, id)
	if err != nil {
		return nil, err
	}
	if !r.CanEdit {
		if r.Status != "draft" {
			return nil, engine.InvalidCode("validation.report.status_sent", "status", "il report è già stato inviato e non si modifica")
		}
		return nil, engine.ErrForbidden
	}
	if err := reportsql.New(tx).LockReport(ctx, id); err != nil {
		return nil, err
	}
	return r, nil
}

// Update modifica una bozza di status report; un report già inviato non si modifica. Rifiuta con ErrConflict
// se la versione non è quella letta da chi scrive, controlla i semafori e il periodo, scrive l'audit e
// restituisce il report riletto.
func (s *Service) Update(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, in Input) (*core.Report, error) {
	r, err := s.lockDraft(ctx, tx, actor, id)
	if err != nil {
		return nil, err
	}
	if in.Version != r.Version {
		return nil, engine.ErrConflict
	}
	for f, v := range map[string]*string{"overall": in.Overall, "schedule": in.Schedule, "cost": in.Cost, "scope": in.Scope, "risk": in.Risk} {
		if err := validRAG(f, v); err != nil {
			return nil, err
		}
	}
	start, end, err := updatedPeriod(r, in)
	if err != nil {
		return nil, err
	}
	sec, err := updatedSections(r, in)
	if err != nil {
		return nil, err
	}
	pick := func(v *string, cur string) string {
		if v != nil {
			return *v
		}
		return cur
	}
	sum, _ := json.Marshal(sec)
	startAt, err := core.ParseOptionalDay(start)
	if err != nil {
		return nil, err
	}
	endAt, err := core.ParseDay("period_end", end)
	if err != nil {
		return nil, err
	}
	err = reportsql.New(tx).UpdateReport(ctx, reportsql.UpdateReportParams{ID: id, PeriodStart: startAt, PeriodEnd: endAt,
		Overall: pick(in.Overall, r.Overall), Schedule: new(pick(in.Schedule, r.Schedule)), Cost: new(pick(in.Cost, r.Cost)),
		Scope: new(pick(in.Scope, r.Scope)), Risk: new(pick(in.Risk, r.Risk)), Summary: sum})
	if err != nil {
		if strings.Contains(err.Error(), "status_reports_tenant_id_element_id_period_end_key") || strings.Contains(err.Error(), "duplicate key") {
			return nil, engine.Duplicate("period_end", "esiste già un report con fine periodo %s", end)
		}
		return nil, err
	}
	return s.Get(ctx, tx, actor, id)
}

// updatedPeriod calcola inizio e fine del periodo dopo la modifica e ne controlla l'ordine.
func updatedPeriod(r *core.Report, in Input) (*string, string, error) {
	start, end := r.PeriodStart, r.PeriodEnd
	if in.PeriodEnd != nil {
		t, err := core.ParseDay("period_end", *in.PeriodEnd)
		if err != nil {
			return nil, "", err
		}
		end = core.Day(t)
	}
	if in.PeriodStart != nil {
		if *in.PeriodStart == "" {
			start = nil
		} else {
			t, err := core.ParseDay("period_start", *in.PeriodStart)
			if err != nil {
				return nil, "", err
			}
			v := core.Day(t)
			start = &v
		}
	}
	if start != nil && *start > end {
		return nil, "", engine.InvalidCode("validation.report.status_period_inverted", "period_start", "l'inizio del periodo è dopo la fine")
	}
	return start, end, nil
}

// updatedSections sostituisce le sezioni se arrivano nella modifica, limitandone la lunghezza.
func updatedSections(r *core.Report, in Input) (core.Sections, error) {
	sec := r.Sections
	if in.Sections != nil {
		sec = *in.Sections
		if sec.Notes == nil {
			sec.Notes = map[string]string{}
		}
		for _, t := range []string{sec.Summary, sec.Done, sec.Next, sec.Risks, sec.Decisions} {
			if len(t) > 20000 {
				return sec, engine.TooLong("sections", 20000, "testo troppo lungo (massimo 20.000 caratteri per sezione)")
			}
		}
	}
	return sec, nil
}

// Refresh ricalcola la fotografia dei dati della bozza (i testi restano).
func (s *Service) Refresh(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) (*core.Report, error) {
	r, err := s.lockDraft(ctx, tx, actor, id)
	if err != nil {
		return nil, err
	}
	el, err := s.request(ctx, tx, actor, r.ElementID)
	if err != nil {
		return nil, err
	}
	end, _ := core.ParseDay("period_end", r.PeriodEnd)
	sn, err := s.snapshot(ctx, tx, actor, el, end)
	if err != nil {
		return nil, err
	}
	data, _ := json.Marshal(sn)
	if err := reportsql.New(tx).RefreshReportData(ctx, reportsql.RefreshReportDataParams{ID: id, Data: data}); err != nil {
		return nil, err
	}
	return s.Get(ctx, tx, actor, id)
}

// Delete elimina una bozza.
func (s *Service) Delete(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) error {
	r, err := s.lockDraft(ctx, tx, actor, id)
	if err != nil {
		return err
	}
	if err := reportsql.New(tx).DeleteDraftReport(ctx, id); err != nil {
		return err
	}
	return audit.AppendPayload(ctx, tx, audit.Event{Action: "status_report.delete", EntityType: "status_report", EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, core.ReportAudit{Element: r.ElementID})
}

// Submit invia il report: da qui è immutabile. Aggiorna la periodicità (prossima
// scadenza) e avvisa chi segue la richiesta (sponsor, PMO, osservatori).
func (s *Service) Submit(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) (*core.Report, error) {
	r, err := s.lockDraft(ctx, tx, actor, id)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(r.Sections.Summary) == "" {
		return nil, engine.Required("sections", "scrivi la sintesi prima di inviare")
	}
	q := reportsql.New(tx)
	if err := q.SubmitReport(ctx, reportsql.SubmitReportParams{ID: id, AuthorID: sqlval.OptionalString(actor.MemberID)}); err != nil {
		return nil, err
	}
	st, err := core.GetSettings(ctx, tx)
	if err != nil {
		return nil, err
	}
	freq, err := q.ScheduleFrequency(ctx, r.ElementID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	eff := st.Frequency
	if freq != nil {
		eff = *freq
	}
	end, _ := core.ParseDay("period_end", r.PeriodEnd)
	var next *time.Time
	if eff != "off" {
		next = new(core.AddPeriod(end, eff))
	}
	// La scadenza avanza solo se il report è il più recente.
	if err := q.RecordSubmission(ctx, reportsql.RecordSubmissionParams{ElementID: r.ElementID, NextDue: next, ReportID: id,
		Overall: &r.Overall, PeriodEnd: &end, UpdatedBy: sqlval.OptionalString(actor.MemberID)}); err != nil {
		return nil, err
	}
	if err := engine.AddActivity(ctx, tx, r.ElementID, actor.MemberID, "report", "submitted",
		core.SubmittedActivity{Overall: r.Overall, PeriodEnd: r.PeriodEnd, Report: id}, nil); err != nil {
		return nil, err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "status_report.submit", EntityType: "status_report", EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP},
		core.ReportAudit{Element: r.ElementID, PeriodEnd: &r.PeriodEnd, Overall: &r.Overall}); err != nil {
		return nil, err
	}
	if _, err := notify.EmitPayload(ctx, tx, notify.Notice{Kind: notify.KindReport, ElementID: r.ElementID, ActorID: actor.MemberID, Followers: true},
		core.SubmittedPayload{Event: "submitted", Overall: r.Overall, PeriodEnd: r.PeriodEnd}); err != nil {
		return nil, err
	}
	return s.Get(ctx, tx, actor, id)
}

// Acknowledge: lo sponsor (o il PMO) prende visione del report inviato.
func (s *Service) Acknowledge(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) (*core.Report, error) {
	r, err := s.Get(ctx, tx, actor, id)
	if err != nil {
		return nil, err
	}
	if !r.CanAcknowledge {
		if r.Status != "submitted" || r.AcknowledgedAt != nil {
			return nil, engine.InvalidCode("validation.report.status_not_awaiting", "status", "il report non è in attesa di presa visione")
		}
		return nil, engine.ErrForbidden
	}
	// Chi amministra l'organizzazione prende visione d'ufficio anche del report che ha scritto lui (engine/by_admin.go).
	if r.AuthorID != nil && *r.AuthorID == actor.MemberID {
		if err := engine.RecordByAdmin(ctx, tx, actor, engine.ByAdmin{Action: "status_report.acknowledge_own", ElementID: r.ElementID,
			InPlaceOf: "lo sponsor o il PMO", NeedReason: true}); err != nil {
			return nil, err
		}
	}
	if err := reportsql.New(tx).AcknowledgeReport(ctx, reportsql.AcknowledgeReportParams{ID: id, MemberID: actor.MemberID}); err != nil {
		return nil, err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "status_report.acknowledge", EntityType: "status_report", EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, core.ReportAudit{Element: r.ElementID}); err != nil {
		return nil, err
	}
	return s.Get(ctx, tx, actor, id)
}

// ScheduleInput: periodicità della richiesta ("" = quella del tenant) e prossima scadenza.
type ScheduleInput struct {
	Frequency *string `json:"frequency"`
	NextDue   *string `json:"next_due"`
}

// SetSchedule imposta periodicità (weekly, biweekly, monthly, off; vuoto = quella dell'organizzazione) e
// prossima scadenza degli status report di una richiesta. Con off la scadenza si azzera. Serve poter scrivere
// i report della richiesta; restituisce l'elenco aggiornato.
func (s *Service) SetSchedule(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, in ScheduleInput) (*List, error) {
	el, err := s.request(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	if ok, err := s.canEdit(ctx, tx, actor, el.ID); err != nil {
		return nil, err
	} else if !ok {
		return nil, engine.ErrForbidden
	}
	var freq *string
	if in.Frequency != nil && *in.Frequency != "" {
		if _, ok := core.Frequencies[*in.Frequency]; !ok {
			return nil, engine.InvalidValue("frequency", "periodicità non ammessa (weekly, biweekly, monthly, off)")
		}
		freq = in.Frequency
	}
	var next *time.Time
	if in.NextDue != nil && *in.NextDue != "" {
		t, err := core.ParseDay("next_due", *in.NextDue)
		if err != nil {
			return nil, err
		}
		next = &t
	}
	off := freq != nil && *freq == "off"
	if off {
		next = nil
	}
	if err := reportsql.New(tx).SetReportSchedule(ctx, reportsql.SetReportScheduleParams{ElementID: el.ID, Frequency: freq, NextDue: next,
		UpdatedBy: sqlval.OptionalString(actor.MemberID), SetNextDue: in.NextDue != nil || off}); err != nil {
		return nil, err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "status_report.schedule", EntityType: el.TypeKey, EntityID: el.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP},
		core.ScheduleAudit{Frequency: freq, NextDue: core.DayPtr(next)}); err != nil {
		return nil, err
	}
	return s.List(ctx, tx, actor, el.ID)
}
