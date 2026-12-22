package automation

import (
	"regia/internal/engine/element"
)

func (r *OrgRule) auditView() *element.OrgRuleView {
	rec := make([]element.OrgRecipient, len(r.Recipients))
	for i, c := range r.Recipients {
		rec[i] = element.OrgRecipient{Kind: c.Kind, ID: c.ID, Key: c.Key}
	}
	return &element.OrgRuleView{Event: r.Event, Stage: r.Stage, When: r.When, Recipients: rec, Email: r.Email, Message: r.Message, Enabled: r.Enabled}
}
