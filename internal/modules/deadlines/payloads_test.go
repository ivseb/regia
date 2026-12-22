package deadlines

import (
	"encoding/json"
	"testing"
)

func TestClassAuditJSONContract(t *testing.T) {
	b, _ := json.Marshal(classCreateAudit{Key: "k", MaxDays: 30, MaxRenewals: 1})
	if string(b) != `{"key":"k","max_days":30,"max_renewals":1}` {
		t.Fatal(string(b))
	}
	b, _ = json.Marshal(classUpdateAudit{Key: "k", MaxDays: 30, MaxRenewals: 1, Archived: true})
	if string(b) != `{"key":"k","max_days":30,"max_renewals":1,"archived":true}` {
		t.Fatal(string(b))
	}
}
