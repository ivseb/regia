package todo

import (
	"encoding/json"
	"testing"

	"regia/internal/engine/approval"
	"regia/internal/modules/portfolio"
	"regia/internal/modules/testmgmt"
	"regia/internal/modules/todo"
)

// Le liste mantengono la chiave «items»; la notifica del budget le chiavi di sempre.
func TestOutJSONContract(t *testing.T) {
	b, _ := json.Marshal(itemsOut[string]{Items: []string{}})
	if string(b) != `{"items":[]}` {
		t.Fatal(string(b))
	}
	b, _ = json.Marshal(budgetAskNotice{Event: "e", Title: "t"})
	if string(b) != `{"event":"e","title":"t"}` {
		t.Fatal(string(b))
	}
	b, _ = json.Marshal(readyActionAudit{Input: map[string]any{"a": 1}, Result: map[string]any{}, ProposalID: ""})
	if string(b) != `{"input":{"a":1},"result":{},"needs_approval":false,"proposal_id":""}` {
		t.Fatal(string(b))
	}
}

// La firma dei test può stare su una richiesta, ma chi la mette non ne decide il finanziamento: valutazioni ancora
// aperte e posto in graduatoria riguardano un'altra decisione.
func TestAcceptanceDecisionSkipsFundingFacts(t *testing.T) {
	gap := &todo.DecisionGap{Open: 2, Mandatory: 1, Requirements: 3}
	rk := &portfolio.Ranking{}
	byID := map[string]*portfolio.Item{"r": {}}
	row := func(subject string) todoDecision {
		return newTodoDecision(approval.InboxItem{ElementID: "r", ApprovalSubject: subject}, todo.DecisionMeta{Subject: subject, Type: "business_request"}, gap, rk, byID)
	}
	if d := row("stage_gate"); d.ReviewsMandatoryOpen != 1 || d.Position == nil {
		t.Fatalf("il passaggio della richiesta mostra lacune e graduatoria: %+v", d)
	}
	if d := row(testmgmt.SubjectAcceptance); d.ReviewsOpen != 0 || d.ReviewsMandatoryOpen != 0 || d.RequirementsToAccept != 0 || d.Position != nil {
		t.Fatalf("la firma dei test no: %+v", d)
	}
}
