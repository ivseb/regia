package change

import (
	"encoding/json"

	"regia/internal/modules/projects/core"
	"regia/internal/modules/projects/internal/changesql"
)

// ChangeOpenedActivity è il contenuto dell'evento di storia che segna l'apertura di una change request.
type ChangeOpenedActivity struct {
	ChangeRequest string `json:"change_request"`
	Origin        string `json:"origin"`
}

// ChangeOpenedAudit è il contenuto della riga di registro scritta all'apertura di una change request.
type ChangeOpenedAudit struct {
	ProjectID  string `json:"project_id"`
	Origin     string `json:"origin"`
	Deviations int    `json:"deviations"`
}

// ChangeWithdrawnActivity è il contenuto dell'evento di storia scritto quando una change request è ritirata.
type ChangeWithdrawnActivity struct {
	ChangeRequest string `json:"change_request"`
	Was           string `json:"was"`
}

// ChangeWithdrawnAudit è il contenuto della riga di registro scritta al ritiro di una change request.
type ChangeWithdrawnAudit struct {
	ProjectID         string  `json:"project_id"`
	Status            string  `json:"status"`
	ApprovalRequestID *string `json:"approval_request_id"`
}

// ChangeDeadline è il contenuto dell'evento che segnala la scadenza di una change request.
type ChangeDeadline struct {
	Deadline      string `json:"deadline"`
	ChangeRequest string `json:"change_request"`
}

// ChangeClosedActivity è il contenuto dell'evento di storia scritto alla chiusura di una change request.
type ChangeClosedActivity struct {
	Outcome string `json:"outcome"`
	Comment string `json:"comment"`
}

// ChangeFromRow costruisce la change request della risposta dalla riga dell'elenco, con elenchi mai nulli.
func ChangeFromRow(row changesql.ListChangesRow) (ChangeRequest, error) {
	c := ChangeRequest{
		ID: row.ID, Key: row.Ref, Title: row.Title, State: row.State, StateCategory: row.StateCategory,
		Status: row.Status, Origin: row.Origin, Reason: row.Reason, NewBaselineID: row.NewBaselineID, ApprovalRequestID: row.ApprovalRequestID,
		BudgetPct: row.BudgetPct, Tolerance: core.Tolerance{Days: int(row.ToleranceDays), BudgetPct: row.ToleranceBudgetPct},
		ProposedEnd: row.ProposedEnd, CurrentTarget: row.CurrentTarget,
		ProposedBudgetCents: row.ProposedBudgetCents, CurrentBudgetCents: row.CurrentBudgetCents,
		CreatedAt: row.CreatedAt, DecidedAt: row.DecidedAt, CreatedBy: row.DisplayName, Deviations: []Deviation{},
	}
	if row.Baseline != nil {
		number := int(*row.Baseline)
		c.Baseline = &number
	}
	if row.NewBaseline != nil {
		number := int(*row.NewBaseline)
		c.NewBaseline = &number
	}
	if row.BlockedCode != nil {
		c.Blocked = &Blocker{Code: *row.BlockedCode}
		if len(row.BlockedParams) > 0 {
			_ = json.Unmarshal(row.BlockedParams, &c.Blocked.Params)
		}
	}
	if err := json.Unmarshal(row.Deviations, &c.Deviations); err != nil {
		return c, err
	}
	return c, nil
}
