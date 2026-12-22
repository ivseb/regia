//go:build devtools

package itest

import (
	"context"
	"net/http"
	"testing"
	"time"
)

// «Chi poteva vedere il progetto in quella data?» si risponde anche dalla storia delle appartenenze all'unità:
// chi era nel team in quel giorno compare, chi è entrato dopo o è uscito prima no.
func TestScenarioWhoCouldSeeFromMembershipHistory(t *testing.T) {
	e, _, _, mobile, key, _, _ := reorgSetup(t)
	ctx := context.Background()
	for _, q := range []string{
		`update org_units set created_at = now() - interval '60 days' where tenant_id = $1`,
		`update elements set created_at = now() - interval '60 days' where tenant_id = $1`,
	} {
		if _, err := testDB.Owner.Exec(ctx, q, e.tenantID); err != nil {
			t.Fatal(err)
		}
	}
	member := func(name string, joined, left int) {
		t.Helper()
		u := unitMember(t, e, name)
		var valid any
		if left != 0 {
			valid = time.Now().AddDate(0, 0, left).Format(time.DateOnly)
		}
		if _, err := testDB.Owner.Exec(ctx, `insert into unit_members (tenant_id, unit_id, member_id, created_at, valid_to) values ($1, $2, $3, now() + make_interval(days => $4), $5::date)`,
			e.tenantID, mobile, u.member, joined, valid); err != nil {
			t.Fatal(err)
		}
	}
	member("uscita", -40, -10) // nel team dal 40° al 10° giorno fa
	member("presente", -40, 0) // nel team da sempre
	member("entrata", -5, 0)   // entrata cinque giorni fa
	viewers := func(daysAgo int) map[string]string {
		out := map[string]string{}
		day := time.Now().AddDate(0, 0, -daysAgo).Format(time.DateOnly)
		for _, v := range e.admin.do("GET", "/api/v1/elements/"+key+"/viewers-at?at="+day, nil, http.StatusOK)["viewers"].([]any) {
			v := v.(map[string]any)
			out[v["name"].(string)] = v["reasons"].([]any)[0].(map[string]any)["kind"].(string)
		}
		return out
	}
	old := viewers(20)
	if old["uscita"] != "membership" || old["presente"] != "membership" || old["entrata"] != "" {
		t.Fatalf("venti giorni fa: %v", old)
	}
	recent := viewers(2)
	if recent["uscita"] != "" || recent["presente"] != "membership" || recent["entrata"] != "membership" {
		t.Fatalf("due giorni fa: %v", recent)
	}
}
