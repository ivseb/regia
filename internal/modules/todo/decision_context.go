package todo

import (
	"context"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/approval"
	"regia/internal/modules/report"
	"regia/internal/modules/todo/internal/todosql"
	"regia/internal/platform/sqlval"
)

// FillVulnExceptions aggiunge alle decisioni sulle eccezioni per vulnerabilità i dati su cui si
// decide: senza, chi approva vede solo il nome dell'applicazione.
func FillVulnExceptions(ctx context.Context, tx pgx.Tx, out []Decision) error {
	var steps []string
	for _, d := range out {
		if d.ApprovalSubject == approval.AreaVuln {
			steps = append(steps, d.StepID)
		}
	}
	if len(steps) == 0 {
		return nil
	}
	q := todosql.New(tx)
	rows, err := q.VulnExceptionsOfSteps(ctx, steps)
	if err != nil {
		return err
	}
	byStep, byExc := map[string]*VulnException{}, map[string]*VulnException{}
	var excIDs []string
	for _, r := range rows {
		e := &VulnException{Findings: []ExcFinding{}, Code: "EV-" + strconv.Itoa(int(r.Number)), Reason: r.Reason, Compensating: r.Compensating,
			Until: r.Until, RequestedBy: r.RequestedBy, Total: int(r.Total)}
		byStep[r.StepID], byExc[r.ExceptionID] = e, e
		excIDs = append(excIDs, r.ExceptionID)
	}
	if len(excIDs) > 0 {
		// Le più gravi prima, al massimo otto per eccezione: il totale dice se ce ne sono altre.
		findings, err := q.VulnExceptionFindings(ctx, excIDs)
		if err != nil {
			return err
		}
		for _, f := range findings {
			if e := byExc[f.Exc]; e != nil {
				e.Findings = append(e.Findings, ExcFinding{ID: f.ID, CVE: f.Cve, Package: f.Pkg, Severity: f.Severity})
			}
		}
	}
	for i := range out {
		out[i].VulnException = byStep[out[i].StepID]
	}
	return nil
}

// FillDecisionContext riempie Context: chi ha chiesto per ogni decisione, e i dati di override e deroghe.
func FillDecisionContext(ctx context.Context, tx pgx.Tx, out []Decision) error {
	if len(out) == 0 {
		return nil
	}
	ids := make([]string, 0, len(out))
	for _, d := range out {
		ids = append(ids, d.StepID)
	}
	byStep := map[string]*Context{}
	get := func(id string) *Context {
		if byStep[id] == nil {
			byStep[id] = &Context{}
		}
		return byStep[id]
	}
	for _, fill := range []func(context.Context, pgx.Tx, []string, func(string) *Context) error{
		fillRequesters, fillOverrides, fillExceptions, fillTransfers, fillPhaseGates,
	} {
		if err := fill(ctx, tx, ids, get); err != nil {
			return err
		}
	}
	for i := range out {
		out[i].Context = byStep[out[i].StepID]
	}
	return nil
}

// fillRequesters dice chi ha chiesto ciascuna decisione.
func fillRequesters(ctx context.Context, tx pgx.Tx, ids []string, get func(string) *Context) error {
	rows, err := todosql.New(tx).DecisionRequesters(ctx, ids)
	if err != nil {
		return err
	}
	for _, r := range rows {
		if r.RequestedBy != "" {
			get(r.StepID).RequestedBy = r.RequestedBy
		}
	}
	return nil
}

// fillOverrides aggiunge applicazione, ambiente, versione, motivo e durata degli override dei cancelli.
func fillOverrides(ctx context.Context, tx pgx.Tx, ids []string, get func(string) *Context) error {
	rows, err := todosql.New(tx).DecisionOverrides(ctx, ids)
	if err != nil {
		return err
	}
	for _, r := range rows {
		c := get(r.StepID)
		c.Application, c.Environment, c.Version, c.Reason, c.Hours = r.Application, r.Environment, r.Version, r.Reason, int(r.Hours)
	}
	return nil
}

// fillExceptions aggiunge requisito, motivo, misure compensative e scadenza delle deroghe.
func fillExceptions(ctx context.Context, tx pgx.Tx, ids []string, get func(string) *Context) error {
	rows, err := todosql.New(tx).DecisionExceptions(ctx, ids)
	if err != nil {
		return err
	}
	for _, r := range rows {
		c := get(r.StepID)
		c.Requirement, c.Reason, c.Compensating, c.Until = r.Requirement, r.Reason, r.Compensating, r.Until
	}
	return nil
}

// fillTransfers aggiunge il motivo dei trasferimenti tra due aree, che non hanno una scheda da aprire.
func fillTransfers(ctx context.Context, tx pgx.Tx, ids []string, get func(string) *Context) error {
	rows, err := todosql.New(tx).DecisionTransfers(ctx, ids)
	if err != nil {
		return err
	}
	for _, r := range rows {
		get(r.StepID).Reason = r.Reason
	}
	return nil
}

// fillPhaseGates aggiunge la fase, quella che segue e i documenti interni dei cancelli di fase.
func fillPhaseGates(ctx context.Context, tx pgx.Tx, ids []string, get func(string) *Context) error {
	rows, err := todosql.New(tx).DecisionPhaseGates(ctx, ids)
	if err != nil {
		return err
	}
	for _, r := range rows {
		c := get(r.StepID)
		c.Phase, c.NextPhase = r.Name, r.NextPhase
		if r.Document != "" {
			c.Documents = append(c.Documents, ContextDocs{Title: r.Document, Approved: r.Approved})
		}
	}
	return nil
}

// DueReports: gli status report da scrivere (scadenza vicina o passata) sulle richieste di cui l'attore è
// project manager o, in mancanza, demand manager (gli stessi destinatari dei promemoria).
func DueReports(ctx context.Context, tx pgx.Tx, memberID string) ([]Report, error) {
	out := []Report{}
	st, err := report.GetSettings(ctx, tx)
	if err != nil || len(st.Phases) == 0 || st.Frequency == "off" {
		return out, err
	}
	today := time.Now().UTC().Format(time.DateOnly)
	rows, err := todosql.New(tx).DueReports(ctx, todosql.DueReportsParams{Phases: st.Phases, Frequency: st.Frequency,
		ReminderDays: int32(st.ReminderDays), Today: today, MemberID: memberID})
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		out = append(out, Report{ID: r.ID, Key: sqlval.Deref(r.Ref), Title: r.Title, Due: r.Due, Late: r.Due < today, Draft: r.Draft})
	}
	return out, nil
}

// NextMeeting: la prima seduta in programma degli organi di cui l'attore fa parte; se non è di nessun
// organo, la prima del tenant, ma solo a chi legge tutta l'organizzazione (orgWide): chi legge alcune
// unità non apre le sedute degli altri organi.
func NextMeeting(ctx context.Context, tx pgx.Tx, memberID string, orgWide bool) (*Meeting, error) {
	for _, mine := range []bool{true, false} {
		if !mine && !orgWide {
			break
		}
		m, err := todosql.New(tx).NextMeeting(ctx, todosql.NextMeetingParams{MemberID: memberID, Mine: mine})
		if err == nil {
			return &Meeting{At: m.ScheduledAt, Body: m.Name, Title: m.Title}, nil
		}
		if err != pgx.ErrNoRows {
			return nil, err
		}
	}
	return nil, nil
}
