package portfolio

import (
	"context"
	"time"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/portfolio"
	"regia/internal/platform/audit"
)

// outcomeView è la risposta del piano del beneficio. I campi seguono l'ordine alfabetico delle chiavi,
// come il documento che sostituiscono.
type outcomeView struct {
	Admin     bool      `json:"admin"`
	CanDecide bool      `json:"can_decide"`
	CanPlan   bool      `json:"can_plan"`
	Created   time.Time `json:"created"`
	Formal    bool      `json:"formal"`
	Office    bool      `json:"office"`
	// Plan è il documento del piano composto dal database: il suo contenuto è libero, quindi resta generico.
	Plan       any     `json:"plan"`
	Production *string `json:"production"`
}

// outcomeAudit è il dato scritto nel registro per le azioni sul beneficio.
type outcomeAudit struct {
	Baseline   *float64 `json:"baseline"`
	Checkpoint int      `json:"checkpoint"`
	Metric     string   `json:"metric"`
	Owner      string   `json:"owner"`
	Revision   int      `json:"revision"`
	Start      string   `json:"start"`
	Target     *float64 `json:"target"`
}

type checkpointList struct {
	Items []portfolio.CheckpointReminder `json:"items"`
}

type scorecardList struct {
	Items []portfolio.Scorecard `json:"items"`
}

// appendOutcomeAudit scrive nel registro l'azione sul beneficio con i dati della richiesta.
func appendOutcomeAudit(ctx context.Context, tx pgx.Tx, a engine.Actor, id string, in outcomeInput) error {
	ev := audit.Event{Action: "portfolio.value." + in.Action, EntityType: "element", EntityID: id, ActorAccountID: a.AccountID, ActorMemberID: a.MemberID, IP: a.IP}
	return audit.AppendPayload(ctx, tx, ev, outcomeAudit{Checkpoint: in.Checkpoint, Revision: in.Revision, Metric: in.Metric, Start: in.Start,
		Baseline: in.Baseline, Target: in.Target, Owner: in.Owner})
}
