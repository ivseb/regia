package release

import (
	"encoding/json"
	"reflect"
	"testing"
	"time"

	"regia/internal/modules/devsecops/ops"
	"regia/internal/modules/devsecops/plan"
	"regia/internal/platform/i18n"
)

func TestChangeWindowReading(t *testing.T) {
	for in, want := range map[string]string{"Emergenza": plan.ChangeClassEmerg, "emergency": plan.ChangeClassEmerg, "Standard": plan.ChangeClassStandard,
		"Normale": plan.ChangeClassNormal, "normal": plan.ChangeClassNormal, "": "", "boh": ""} {
		if got := plan.ClassOf(in); got != want {
			t.Errorf("classOf(%q) = %q, atteso %q", in, got, want)
		}
	}
	for _, c := range []struct {
		in  string
		end bool
		out string
	}{
		{"2026-12-10T20:00:00Z", false, "2026-12-10T20:00:00Z"},
		{"2026-12-10T20:00:00+01:00", false, "2026-12-10T19:00:00Z"},
		{"2026-12-10T20:00", false, "2026-12-10T20:00:00Z"},
		{"2026-12-10", false, "2026-12-10T00:00:00Z"},
		{"2026-12-10", true, "2026-12-10T23:59:00Z"},
		{"", false, ""},
		{"domani sera", false, ""},
	} {
		got := plan.ParseFlexTime(c.in, c.end)
		switch {
		case c.out == "" && got != nil:
			t.Errorf("%q: atteso nil, trovato %v", c.in, got)
		case c.out != "" && (got == nil || got.Format(time.RFC3339) != c.out):
			t.Errorf("%q: atteso %s, trovato %v", c.in, c.out, got)
		}
	}
	loc, _ := time.LoadLocation("Europe/Rome")
	a := time.Date(2026, 12, 10, 20, 0, 0, 0, loc)
	if got := plan.WindowSpanText(a, a.Add(3*time.Hour)); got != "gio 10/12, 20:00–23:00" {
		t.Errorf("finestra di un giorno: %q", got)
	}
	got := plan.WindowSpanText(a, a.Add(6*time.Hour))
	if got != "dal gio 10/12 20:00 al ven 11/12 02:00" {
		t.Errorf("finestra su due giorni: %q", got)
	}
	if en := i18n.Phrase(i18n.En, "Dentro la finestra autorizzata del change CHG-12 ("+got+")."); en != "Inside the authorized window of change CHG-12 (from Thu 10/12 20:00 to Fri 11/12 02:00)." {
		t.Errorf("inglese: %q", en)
	}
	if en := i18n.Phrase(i18n.En, "Condizione del CAB aperta: rollback provato in collaudo (responsabile A. Bassi, entro 15/12/2026)."); en != "Open CAB condition: rollback provato in collaudo (owner A. Bassi, by 15/12/2026)." {
		t.Errorf("inglese condizione: %q", en)
	}
}

func TestChangeFileVerdict(t *testing.T) {
	d := &CertData{ChangeFile: &ChangeFile{
		Verifications: []ChangeFileCheck{{Item: "Log puliti", Outcome: "ok"}, {Item: "Conti tornano", Outcome: "ko"}},
		Conditions:    []ChangeFileCond{{Text: "rollback provato", Status: "open"}, {Text: "avviso ai clienti", Status: "met"}},
	}}
	v := certVerdict(d)
	got := map[string]int{}
	for _, f := range v.Findings {
		got[f.Kind] = f.Count
	}
	if v.Outcome != VerdictFindings || got["change_checks_ko"] != 1 || got["change_conditions_open"] != 1 {
		t.Fatalf("verdetto: %+v", v)
	}
	if v := certVerdict(&CertData{ChangeFile: &ChangeFile{}}); len(v.Findings) != 0 {
		t.Fatalf("fascicolo senza rilievi: %+v", v)
	}
}

// Le chiavi dei dati scritti nel registro sono lette altrove: il JSON dei tipi deve restare quello delle vecchie mappe.
func TestAuditPayloadsKeepKeys(t *testing.T) {
	sha, rev, on := "", 3, true
	for name, c := range map[string]struct {
		in   any
		want string
	}{
		"azione senza credenziale": {ops.OpsActionPayload{Kind: "rescan", Name: "n", Engine: "github", Workflow: "w.yml", Ref: "main", Created: true},
			`{"kind":"rescan","name":"n","engine":"github","workflow":"w.yml","ref":"main","created":true}`},
		"azione con revisione e credenziale": {ops.OpsActionPayload{Kind: "k", Created: false, Revision: &rev, Enabled: &on, TriggerToken: "set"},
			`{"kind":"k","name":"","engine":"","workflow":"","ref":"","created":false,"revision":3,"enabled":true,"trigger_token":"set"}`},
		"richiesta respinta senza sha": {ops.OpsRequestPayload{Number: 4, Kind: "rescan", Params: map[string]string{}, Status: "rejected", Reason: "production", Via: "team"},
			`{"number":4,"kind":"rescan","action":"","service":"","params":{},"status":"rejected","reason":"production","via":"team"}`},
		"richiesta avviata con sha vuoto": {ops.OpsRequestPayload{Number: 5, Params: map[string]string{"service": "s"}, Status: "failed", SHA: &sha},
			`{"number":5,"kind":"","action":"","service":"","params":{"service":"s"},"status":"failed","reason":"","sha":"","via":""}`},
		"piano senza data": {plan.ReleasePlanCreatedPayload{Version: "1.0", Environment: "prod"},
			`{"version":"1.0","application":"","space":"","service":"","environment":"prod","change":"","asset_release":"","planned_for":null}`},
		"blocco": {plan.BlackoutPayload{From: "2026-12-01", To: "2026-12-02", Label: "l", Environments: []string{}},
			`{"from":"2026-12-01","to":"2026-12-02","label":"l","environments":[]}`},
	} {
		raw, err := json.Marshal(c.in)
		if err != nil {
			t.Fatal(err)
		}
		var got, want map[string]any
		if err := json.Unmarshal(raw, &got); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal([]byte(c.want), &want); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %s, atteso %s", name, raw, c.want)
		}
	}
}
