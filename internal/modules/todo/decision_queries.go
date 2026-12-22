package todo

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/todo/internal/todosql"
	"regia/internal/platform/sqlval"
)

// DecisionMeta è ciò che serve a riconoscere una decisione: l'oggetto dell'approvazione, il tipo
// dell'elemento, l'organo e le regole della politica con cui si è aperta.
type DecisionMeta struct {
	Subject, Type, Body string
	Rules               []byte
}

// DecisionMetas legge i metadati dei passi indicati, con le regole nella versione con cui la richiesta è nata
// (o, per le richieste vecchie, nella politica corrente).
func DecisionMetas(ctx context.Context, tx pgx.Tx, stepIDs []string) (map[string]DecisionMeta, error) {
	rows, err := todosql.New(tx).DecisionMetas(ctx, stepIDs)
	if err != nil {
		return nil, err
	}
	metas := map[string]DecisionMeta{}
	for _, r := range rows {
		metas[r.StepID] = DecisionMeta{Subject: r.Subject, Type: r.Type, Body: r.Body, Rules: r.Rules}
	}
	return metas, nil
}

// DecisionGap conta, per una richiesta, le valutazioni aperte (e tra queste le obbligatorie) e i requisiti da accettare.
type DecisionGap struct{ Open, Mandatory, Requirements int }

// DecisionGaps legge le valutazioni aperte e i requisiti proposti delle richieste indicate; le richieste senza nulla
// da segnalare non compaiono nel risultato.
func DecisionGaps(ctx context.Context, tx pgx.Tx, requestIDs []string) (map[string]*DecisionGap, error) {
	gap := map[string]*DecisionGap{}
	g := func(id string) *DecisionGap {
		if gap[id] == nil {
			gap[id] = &DecisionGap{}
		}
		return gap[id]
	}
	q := todosql.New(tx)
	reviews, err := q.DecisionOpenReviews(ctx, requestIDs)
	if err != nil {
		return nil, err
	}
	for _, r := range reviews {
		g(r.RequestID).Open, g(r.RequestID).Mandatory = int(r.Open), int(r.Mandatory)
	}
	requirements, err := q.DecisionProposedRequirements(ctx, requestIDs)
	if err != nil {
		return nil, err
	}
	for _, r := range requirements {
		g(r.RequestID).Requirements = int(r.Total)
	}
	return gap, nil
}

// RequestSummaries dà l'inizio della descrizione (240 caratteri, spazi compattati) degli elementi indicati
// che ne hanno una.
func RequestSummaries(ctx context.Context, tx pgx.Tx, elementIDs []string) (map[string]string, error) {
	rows, err := todosql.New(tx).RequestSummaries(ctx, elementIDs)
	if err != nil {
		return nil, err
	}
	sums := map[string]string{}
	for _, r := range rows {
		sums[r.ID] = r.Summary
	}
	return sums, nil
}

// PendingChanges legge le change request in attesa dei progetti (o degli elementi) indicati, per identificativo.
func PendingChanges(ctx context.Context, tx pgx.Tx, projectIDs []string) (map[string]*Change, error) {
	// L'approvazione è aperta sul progetto: la change request è quella in attesa di quel progetto.
	rows, err := todosql.New(tx).PendingChanges(ctx, projectIDs)
	if err != nil {
		return nil, err
	}
	changes := map[string]*Change{}
	for _, r := range rows {
		changes[r.ProjectID] = &Change{Reason: r.Reason, ProposedEnd: r.ProposedEnd, CurrentTarget: r.CurrentTarget,
			ProposedBudgetCents: r.ProposedBudgetCents, CurrentBudgetCents: r.CurrentBudgetCents}
	}
	return changes, nil
}

// MemberHasImpacts dice se il membro è referente di almeno un impatto, anche tramite gruppi e team.
// Verificarlo prima evita di pianificare i join sul catalogo e sulle richieste quando il membro non ha impatti.
func MemberHasImpacts(ctx context.Context, tx pgx.Tx, memberID string) (bool, error) {
	return todosql.New(tx).MemberHasImpacts(ctx, memberID)
}

// TeamImpactRows legge gli impatti del membro che aspettano una stima o una decisione (nelle fasi indicate),
// su richieste ancora aperte, i più prossimi alla scadenza per primi.
func TeamImpactRows(ctx context.Context, tx pgx.Tx, memberID string, states []string) ([]Impact, error) {
	rows, err := todosql.New(tx).TeamImpactRows(ctx, todosql.TeamImpactRowsParams{MemberID: memberID, States: states})
	if err != nil {
		return nil, err
	}
	out := make([]Impact, len(rows))
	for i, r := range rows {
		out[i] = Impact{ID: r.ID, Key: sqlval.Deref(r.Ref), Title: r.Title, State: r.State, RequestKey: sqlval.Deref(r.RequestKey),
			RequestTitle: r.RequestTitle, Application: r.Application, ChangeKind: r.ChangeKind, TeamID: r.TeamID, Team: r.TeamName,
			EffortDays: r.EffortDays, From: r.FromDate, To: r.ToDate, Transitions: []Transition{}}
	}
	return out, nil
}

// UnsubmittedWeeks legge le settimane con ore registrate dal membro e non ancora inviate né approvate,
// dalle sei precedenti a quella che inizia il lunedì indicato.
func UnsubmittedWeeks(ctx context.Context, tx pgx.Tx, memberID, monday string) ([]Week, error) {
	rows, err := todosql.New(tx).UnsubmittedWeeks(ctx, todosql.UnsubmittedWeeksParams{MemberID: memberID, Monday: monday})
	if err != nil {
		return nil, err
	}
	var out []Week
	for _, r := range rows {
		out = append(out, Week{Week: r.Wk, Minutes: int(r.Minutes)})
	}
	return out, nil
}

// WeekDayMinutes dà i minuti registrati dal membro in ciascun giorno della settimana che inizia il lunedì indicato.
func WeekDayMinutes(ctx context.Context, tx pgx.Tx, memberID, week string) ([]int, error) {
	rows, err := todosql.New(tx).WeekDayMinutes(ctx, todosql.WeekDayMinutesParams{MemberID: memberID, Week: week})
	if err != nil {
		return nil, err
	}
	days := make([]int, 7)
	for _, r := range rows {
		if r.Day >= 0 && r.Day < 7 {
			days[r.Day] = int(r.Minutes)
		}
	}
	return days, nil
}
