package projects

import (
	"encoding/json"

	"regia/internal/modules/projects/internal/changesql"
)

type changeOpenedActivity struct {
	ChangeRequest string `json:"change_request"`
	Origin        string `json:"origin"`
}

type changeOpenedAudit struct {
	ProjectID  string `json:"project_id"`
	Origin     string `json:"origin"`
	Deviations int    `json:"deviations"`
}

type changeWithdrawnActivity struct {
	ChangeRequest string `json:"change_request"`
	Was           string `json:"was"`
}

type changeWithdrawnAudit struct {
	ProjectID         string  `json:"project_id"`
	Status            string  `json:"status"`
	ApprovalRequestID *string `json:"approval_request_id"`
}

type changeDeadline struct {
	Deadline      string `json:"deadline"`
	ChangeRequest string `json:"change_request"`
}

type changeClosedActivity struct {
	Outcome string `json:"outcome"`
	Comment string `json:"comment"`
}

func changeFromRow(row changesql.ListChangesRow) (ChangeRequest, error) {
	c := ChangeRequest{
		ID: row.ID, Key: row.Ref, Title: row.Title, State: row.State, StateCategory: row.StateCategory,
		Status: row.Status, Origin: row.Origin, Reason: row.Reason, NewBaselineID: row.NewBaselineID, ApprovalRequestID: row.ApprovalRequestID,
		BudgetPct: row.BudgetPct, Tolerance: Tolerance{Days: int(row.ToleranceDays), BudgetPct: row.ToleranceBudgetPct},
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
