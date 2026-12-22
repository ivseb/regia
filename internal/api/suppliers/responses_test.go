package suppliers

import (
	"encoding/json"
	"testing"
	"time"

	"regia/internal/modules/suppliers"
)

func ptr[T any](v T) *T { return &v }

// Le risposte e i dati del registro mantengono le chiavi delle vecchie mappe.
func TestResponsesKeepKeys(t *testing.T) {
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	cases := []struct {
		name string
		got  any
		want string
	}{
		{"elenco", itemsResponse[suppliers.Row]{Items: []suppliers.Row{}}, `{"items":[]}`},
		{"scheda", supplierDetail{People: []suppliers.Person{}, Assignments: []suppliers.Assignment{}},
			`{"supplier":{"id":"","name":"","note":"","archived":false,"created_at":"0001-01-01T00:00:00Z","people":0,"active_applications":0,"next_end":null},"people":[],"assignments":[]}`},
		{"invito senza collegamento", memberAdded{MemberID: "m", Link: nil}, `{"member_id":"m","new_account":false,"link":null,"emailed":false}`},
		{"affidamenti", assignmentsResponse{Items: []supplierAssignment{}, CanManage: true}, `{"items":[],"can_manage":true}`},
		{"portale senza fornitore", portalHome{Applications: []suppliers.PortalApp{}}, `{"supplier":null,"applications":[]}`},
		{"incarichi", securityWorkView{Items: []internalWork{}, People: []workOption{}, Changes: []workOption{}}, `{"items":[],"people":[],"changes":[]}`},
		{"incarichi del fornitore", externalWorkView{Items: []suppliers.WorkItem{}, Now: now}, `{"items":[],"now":"2026-01-02T03:04:05Z"}`},
		{"incarico creato", createdID{ID: "i"}, `{"id":"i"}`},
		{"modifica del nome", supplierUpdateAudit{Name: "N"}, `{"name":"N"}`},
		{"archiviazione falsa", supplierUpdateAudit{Archived: ptr(false)}, `{"archived":false}`},
		{"nota", supplierUpdateAudit{Note: true}, `{"note":true}`},
		{"affidamento", supplierAssignAudit{Assignment: "a", Application: "p", StartsOn: "2026-01-01", EndsOn: "2026-02-01"},
			`{"assignment":"a","application":"p","starts_on":"2026-01-01","ends_on":"2026-02-01"}`},
		{"revoca", supplierRevokeAudit{Assignment: "a", Application: "p"}, `{"assignment":"a","application":"p"}`},
		{"incarico", workAssignmentAudit{AssignmentID: "a"}, `{"assignment_id":"a"}`},
	}
	for _, c := range cases {
		b, err := json.Marshal(c.got)
		if err != nil {
			t.Fatal(err)
		}
		if string(b) != c.want {
			t.Errorf("%s:\n%s\natteso\n%s", c.name, b, c.want)
		}
	}
}
