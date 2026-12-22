package portfolio

import (
	"context"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/portfolio/internal/portfoliosql"
	"regia/internal/platform/audit"
	"regia/internal/platform/sqlval"
)

// CloseValue registra la decisione dello sponsor su un punto di controllo del piano dei benefici, a partire
// dall'approvazione indicata; scrive la decisione e l'evento di audit nella stessa transazione. Il permesso lo
// controlla chi chiama.
func CloseValue(ctx context.Context, tx pgx.Tx, a engine.Actor, req, outcome, comment string) error {
	r, err := portfoliosql.New(tx).DecideValueByApproval(ctx, portfoliosql.DecideValueByApprovalParams{ApprovalID: req,
		Decision: strings.TrimSpace(outcome + " " + comment), DecidedBy: a.MemberID})
	if err != nil {
		return err
	}
	ev := audit.Event{Action: "portfolio.value.decide", EntityType: "element", EntityID: r.RequestID, ActorMemberID: a.MemberID, ActorAccountID: a.AccountID, IP: a.IP}
	return audit.AppendPayload(ctx, tx, ev, valueDecidedPayload{Checkpoint: int(r.Checkpoint), RequestID: req, Outcome: outcome})
}

// LockRequest blocca la riga della richiesta fino alla fine della transazione, per serializzare le scritture
// sul piano del beneficio.
func LockRequest(ctx context.Context, tx pgx.Tx, id string) error {
	return portfoliosql.New(tx).LockRequest(ctx, id)
}

// SponsorAndProduction dice se il membro è sponsor della richiesta (di persona o con un gruppo) e quando è
// entrata in produzione, se è entrata.
func SponsorAndProduction(ctx context.Context, tx pgx.Tx, memberID, requestID string) (sponsor bool, production *string, err error) {
	r, err := portfoliosql.New(tx).SponsorAndProduction(ctx, portfoliosql.SponsorAndProductionParams{MemberID: memberID, RequestID: requestID})
	return r.Sponsor, r.Production, err
}

// ValuePlanJSON dà in JSON il piano del beneficio della richiesta con i passi a 30, 60 e 90 giorni; vuoto
// se il piano non c'è. production è la data di entrata in produzione, da cui contare se il piano non ha un inizio.
func ValuePlanJSON(ctx context.Context, tx pgx.Tx, requestID string, production *string, memberID string) ([]byte, error) {
	return portfoliosql.New(tx).ValuePlanJSON(ctx, portfoliosql.ValuePlanJSONParams{RequestID: requestID, Production: production, MemberID: memberID})
}

// ValuePlan sono i campi con cui si scrive o si rivede il piano del beneficio.
type ValuePlan struct {
	Metric, Unit, Source, Owner, Origin string
	Baseline, Target                    *float64
	Start                               *string
	Revision                            int
}

// SaveValuePlan crea il piano o, se la revisione coincide e nessuna misura è stata registrata, lo aggiorna;
// dice quante righe sono cambiate (0 se il responsabile non è attivo, il piano è cambiato o è già misurato).
func SaveValuePlan(ctx context.Context, tx pgx.Tx, requestID string, v ValuePlan) (int64, error) {
	rev, err := sqlval.Int32(v.Revision)
	if err != nil {
		return 0, err
	}
	return portfoliosql.New(tx).SaveValuePlan(ctx, portfoliosql.SaveValuePlanParams{RequestID: requestID, Metric: v.Metric, Unit: v.Unit, Source: v.Source,
		Baseline: v.Baseline, Target: v.Target, OwnerID: v.Owner, StartOn: v.Start, Origin: v.Origin, Revision: rev})
}

// RecordObservation registra la misura di un punto di verifica (30, 60 o 90 giorni) se il piano è alla revisione
// indicata, la data è maturata e chi misura è il responsabile (o amministra); dice quante righe ha inserito.
func RecordObservation(ctx context.Context, tx pgx.Tx, requestID string, checkpoint int, actual *float64, evidence, authorID string, asAdmin bool, revision int, production *string) (int64, error) {
	cp, err := sqlval.Int32(checkpoint)
	if err != nil {
		return 0, err
	}
	rev, err := sqlval.Int32(revision)
	if err != nil {
		return 0, err
	}
	return portfoliosql.New(tx).RecordObservation(ctx, portfoliosql.RecordObservationParams{RequestID: requestID, Checkpoint: cp,
		Actual: actual, Evidence: evidence, AuthorID: authorID, AsAdmin: asAdmin, Revision: rev, Production: production})
}

// StartValuePlanAt fissa l'inizio del piano alla data di produzione se non ne ha una.
func StartValuePlanAt(ctx context.Context, tx pgx.Tx, requestID string, production *string) error {
	return portfoliosql.New(tx).StartValuePlanAt(ctx, portfoliosql.StartValuePlanAtParams{RequestID: requestID, Production: production})
}

// LinkObservationApproval collega alla misura la richiesta di approvazione che la verifica.
func LinkObservationApproval(ctx context.Context, tx pgx.Tx, requestID string, checkpoint int, approvalID string) error {
	cp, err := sqlval.Int32(checkpoint)
	if err != nil {
		return err
	}
	return portfoliosql.New(tx).LinkObservationApproval(ctx, portfoliosql.LinkObservationApprovalParams{RequestID: requestID, Checkpoint: cp, ApprovalID: approvalID})
}

// ObservationState dice se la misura è stata scritta dal membro e se la sua verifica è già affidata a un'approvazione.
func ObservationState(ctx context.Context, tx pgx.Tx, requestID string, checkpoint int, memberID string) (personal, managed bool, err error) {
	cp, err := sqlval.Int32(checkpoint)
	if err != nil {
		return false, false, err
	}
	r, err := portfoliosql.New(tx).ObservationState(ctx, portfoliosql.ObservationStateParams{RequestID: requestID, Checkpoint: cp, MemberID: memberID})
	return r.Personal, r.Managed, err
}

// DecideObservation scrive la valutazione della misura se non ce n'è ancora una; dice quante righe ha cambiato.
func DecideObservation(ctx context.Context, tx pgx.Tx, requestID string, checkpoint int, decision, memberID string) (int64, error) {
	cp, err := sqlval.Int32(checkpoint)
	if err != nil {
		return 0, err
	}
	return portfoliosql.New(tx).DecideObservation(ctx, portfoliosql.DecideObservationParams{RequestID: requestID, Checkpoint: cp, Decision: decision, MemberID: memberID})
}

// CheckpointReminder è una verifica a 30, 60 o 90 giorni da fare o da valutare.
type CheckpointReminder struct {
	ID     string `json:"-"`
	Key    string `json:"key"`
	Metric string `json:"metric"`
	Day    int    `json:"day"`
	Due    string `json:"due"`
	Review bool   `json:"review"`
}

// MyCheckpoints elenca le verifiche maturate che il membro deve misurare (è il responsabile del piano) o valutare
// (è lo sponsor), per data.
func MyCheckpoints(ctx context.Context, tx pgx.Tx, memberID string) ([]CheckpointReminder, error) {
	rows, err := portfoliosql.New(tx).MyCheckpoints(ctx, memberID)
	if err != nil {
		return nil, err
	}
	out := make([]CheckpointReminder, len(rows))
	for i, r := range rows {
		out[i] = CheckpointReminder{ID: r.ID, Key: r.Key, Metric: r.Metric, Day: int(r.Day), Due: r.Due, Review: r.Review}
	}
	return out, nil
}
