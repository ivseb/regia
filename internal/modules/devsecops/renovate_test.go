package devsecops

import (
	"encoding/json"
	"strings"
	"testing"
)

// La configurazione generata non dipende dall'ordine dei blocchi né dai doppioni, e il confronto
// con il file del repository trova i blocchi mancanti e gli override lasciati al robot.
func TestRenderRenovateDeterministico(t *testing.T) {
	p := DefaultRenovatePolicy()
	a := RenderRenovate(p, "high", []string{"zod", "Minimatch", "lodash", "minimatch"})
	c := RenderRenovate(p, "high", []string{"zod", "lodash", "Minimatch", "minimatch"})
	if string(a) != string(c) {
		t.Fatalf("stesso ingresso in ordine diverso, file diversi:\n%s\n%s", a, c)
	}
	if !strings.HasSuffix(string(a), "}\n") {
		t.Fatal("manca l'a capo finale")
	}
	var f map[string]any
	if err := json.Unmarshal(a, &f); err != nil {
		t.Fatal(err)
	}
	if f["minimumReleaseAge"] != "14 days" || strings.Contains(string(a), `"automerge": true`) {
		t.Fatalf("criticità alta: %s", a)
	}
	// La Dependency Dashboard come oggetto: il booleano Renovate lo considera superato e apre
	// una pull request di «Config Migration».
	if d, _ := f["dependencyDashboard"].(map[string]any); d == nil || d["enabled"] != true {
		t.Fatalf("dependencyDashboard non è {\"enabled\": true}: %v", f["dependencyDashboard"])
	}
	low := RenderRenovate(p, "low", nil)
	if !strings.Contains(string(low), `"automerge": true`) || strings.Contains(string(low), "matchPackageNames") {
		t.Fatalf("criticità bassa: %s", low)
	}
	// Una criticità sconosciuta vale «medium».
	if string(RenderRenovate(p, "boh", nil)) != string(RenderRenovate(p, "medium", nil)) {
		t.Fatal("criticità sconosciuta")
	}

	cur := `{"extends":["config:recommended"],"packageRules":[{"matchPackageNames":["lodash"],"enabled":false}]}`
	cmp := CompareRenovate(a, &cur, p, []string{"lodash", "zod"})
	if cmp.Status != "different" || strings.Join(cmp.MissingLocks, ",") != "zod" || !cmp.OverridesAllowed {
		t.Fatalf("confronto: %+v", cmp)
	}
	same := string(a)
	if cmp := CompareRenovate(a, &same, p, []string{"zod", "Minimatch", "lodash"}); cmp.Status != "aligned" || len(cmp.Differences) != 0 {
		t.Fatalf("file identico: %+v", cmp)
	}
	bad := "{ non json"
	if cmp := CompareRenovate(a, &bad, p, nil); cmp.Status != "invalid" {
		t.Fatalf("file illeggibile: %+v", cmp)
	}
	if cmp := CompareRenovate(a, nil, p, nil); cmp.Status != "unknown" {
		t.Fatalf("file non noto: %+v", cmp)
	}
}

// La politica rifiuta l'unione da sé sulle critiche e i giorni fuori scala.
func TestRenovatePolicyValida(t *testing.T) {
	p := DefaultRenovatePolicy()
	if err := p.validate(); err != nil {
		t.Fatal(err)
	}
	p.Classes["critical"] = RenovateClass{MinReleaseAgeDays: 14, Automerge: "minor"}
	if err := p.validate(); err == nil || !strings.Contains(err.Error(), "critiche") {
		t.Fatalf("automerge sulle critiche: %v", err)
	}
	p = DefaultRenovatePolicy()
	p.Classes["low"] = RenovateClass{MinReleaseAgeDays: 400, Automerge: "patch"}
	if err := p.validate(); err == nil {
		t.Fatal("giorni fuori scala accettati")
	}
}
