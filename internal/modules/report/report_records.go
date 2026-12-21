package report

import (
	"context"
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/report/internal/reportsql"
)

// updateRequestedPayload è il contenuto dell'avviso «chiedi un aggiornamento»: la nota c'è solo se scritta.
type updateRequestedPayload struct {
	Event string `json:"event"`
	Quote string `json:"quote,omitempty"`
}

// askUpdateAudit è il dato che il registro conserva della richiesta: i destinatari e se c'era una nota.
type askUpdateAudit struct {
	To   []string `json:"to"`
	Note bool     `json:"note"`
}

// reminderPayload è il contenuto del promemoria: «due» o «overdue» e la scadenza come data.
type reminderPayload struct {
	Event string `json:"event"`
	Due   string `json:"due"`
}

// settingsAudit è il dato che il registro conserva di una modifica alle impostazioni: i conteggi, non l'elenco.
type settingsAudit struct {
	Frequency    string `json:"frequency"`
	ReminderDays int    `json:"reminder_days"`
	Phases       int    `json:"phases"`
	Regulatory   int    `json:"regulatory"`
}

// indicatorAudit è il dato che il registro conserva di un indicatore: la chiave.
type indicatorAudit struct {
	Key string `json:"key"`
}

// starterAudit conta gli indicatori aggiunti dal pacchetto di partenza.
type starterAudit struct {
	Added int `json:"added"`
}

// reportAudit è il dato che il registro conserva di un'azione su uno status report; i campi vuoti non compaiono.
type reportAudit struct {
	Element   string  `json:"element"`
	PeriodEnd *string `json:"period_end,omitempty"`
	Overall   *string `json:"overall,omitempty"`
}

// scheduleAudit è il dato del registro per la periodicità: «null» dice quella del tenant o nessuna scadenza.
type scheduleAudit struct {
	Frequency *string `json:"frequency"`
	NextDue   *string `json:"next_due"`
}

// submittedActivity è la voce di storia dell'invio del report.
type submittedActivity struct {
	Overall   string `json:"overall"`
	PeriodEnd string `json:"period_end"`
	Report    string `json:"report"`
}

// submittedPayload è il contenuto dell'avviso di invio del report.
type submittedPayload struct {
	Event     string `json:"event"`
	Overall   string `json:"overall"`
	PeriodEnd string `json:"period_end"`
}

// reportRow è la riga di uno status report: le tre query di lettura hanno le stesse colonne.
type reportRow = reportsql.ReportByIDRow

// reportFromRow compone il report; sezioni e fotografia stanno in colonne JSON.
func reportFromRow(row reportRow) (*Report, error) {
	r := &Report{ID: row.ID, ElementID: row.ElementID, ElementKey: row.ElementKey, ElementTitle: row.ElementTitle,
		PeriodStart: dayPtr(row.PeriodStart), PeriodEnd: day(row.PeriodEnd), Status: row.Status, Overall: row.Overall,
		Schedule: row.Schedule, Cost: row.Cost, Scope: row.Scope, Risk: row.Risk, AuthorID: row.AuthorID, Author: row.Author,
		SubmittedAt: row.SubmittedAt, AcknowledgedBy: row.AcknowledgedBy, Acknowledger: row.Acknowledger, AcknowledgedAt: row.AcknowledgedAt,
		Version: int(row.Version), CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt, PrevID: row.PrevID}
	if len(row.Summary) > 0 {
		if err := json.Unmarshal(row.Summary, &r.Sections); err != nil {
			return nil, err
		}
	}
	if r.Sections.Notes == nil {
		r.Sections.Notes = map[string]string{}
	}
	if len(row.Data) > 0 {
		if err := json.Unmarshal(row.Data, &r.Data); err != nil {
			return nil, err
		}
	}
	if r.Data.ReviewsLate == nil {
		r.Data.ReviewsLate = []LateReview{}
	}
	if r.Data.ImpactsBlocked == nil {
		r.Data.ImpactsBlocked = []BlockedImpact{}
	}
	if r.Data.Schedule.Late == nil {
		r.Data.Schedule.Late = []TaskRef{}
	}
	return r, nil
}

// parseOptionalDay legge una data facoltativa AAAA-MM-GG; senza valore resta nulla.
func parseOptionalDay(v *string) (*time.Time, error) {
	if v == nil || *v == "" {
		return nil, nil
	}
	t, err := time.Parse(time.DateOnly, *v)
	if err != nil {
		return nil, err
	}
	return &t, nil
}

// latestSubmittedReport legge l'ultimo report inviato dell'elemento; senza report restituisce pgx.ErrNoRows.
func latestSubmittedReport(ctx context.Context, tx pgx.Tx, elementID string) (*Report, error) {
	row, err := reportsql.New(tx).LatestSubmittedReport(ctx, elementID)
	if err != nil {
		return nil, err
	}
	return reportFromRow(reportRow(row))
}

// panelChoice è la scelta salvata per un pannello del cruscotto: chiave e visibilità, senza l'etichetta.
type panelChoice struct {
	Key     string `json:"key"`
	Visible bool   `json:"visible"`
}
