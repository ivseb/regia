package devsecops

import "testing"

func TestFamigliaDeiControlli(t *testing.T) {
	cases := []struct{ name, control, family, group string }{
		{"build", "", FamilyBuild, "build"},
		{"build (make build, smoke test)", "", FamilyBuild, "build"},
		{"e2e (2/4)", "", FamilyTest, "e2e"},
		{"end-to-end (kind)", "", FamilyTest, "end-to-end"},
		{"ci / test (push)", "", FamilyTest, "ci / test"},
		{"go (fmt, vet, build, test, race, vectors)", "", FamilyTest, "go"},
		{"vulnerabilita / sbom e vulnerabilità", "", FamilyVuln, "vulnerabilita / sbom e vulnerabilità"},
		{"vulnerability scan", "", FamilyVuln, "vulnerability scan"},
		{"dependabot", "", FamilyUpdates, "dependabot"},
		{"renovate / renovate (push)", "", FamilyUpdates, "renovate / renovate"},
		{"workflows (actionlint)", "", FamilyQuality, "workflows"},
		{"deploy (github pages)", "", FamilyDeploy, "deploy"},
		{"npm (@traffic-twin/sdk)", "", FamilyDeploy, "npm"},
		{"goreleaser (archives, sbom, image, signatures)", "", FamilyDeploy, "goreleaser"},
		{"immagine docker", "", FamilyBuild, "immagine docker"},
		{"report-build-status", "", FamilyOther, "report-build-status"},
		{"what changed", "", FamilyOther, "what changed"},
		{"sdk-node (node 22)", "", FamilyOther, "sdk-node"},
		{"frontend", "", FamilyOther, "frontend"},
		{"Unit", "test", FamilyTest, "Unit"},
		{"grype", "dependencies", FamilyVuln, "grype"},
	}
	for _, c := range cases {
		if f := checkFamily(c.name, c.control); f != c.family {
			t.Errorf("%q: famiglia %s, attesa %s", c.name, f, c.family)
		}
		if g := checkGroup(c.name); g != c.group {
			t.Errorf("%q: gruppo %q, atteso %q", c.name, g, c.group)
		}
	}
	if !templateName("sdk-node (node ${{ matrix.node }})") || templateName("sdk-node (node 22)") {
		t.Error("segnaposto della matrice")
	}
}

func TestFamiglieDelServizio(t *testing.T) {
	s := &ObservedService{
		Checks: []ObservedCheck{
			{Name: "e2e (1/4)", Family: FamilyTest, Outcome: "passed"},
			{Name: "e2e (2/4)", Family: FamilyTest, Outcome: "failed"},
			{Name: "build", Family: FamilyBuild, Outcome: "skipped"},
			{Name: "lint", Family: FamilyQuality, Outcome: "not_run"},
			{Name: "frontend", Family: FamilyOther, Outcome: "passed"},
		},
		SBOM: &ObservedArtifact{Version: "1.0"},
	}
	got := map[string]ObservedFamily{}
	for _, f := range serviceFamilies(s) {
		got[f.Key] = f
	}
	if len(got) != len(observedFamilies) {
		t.Fatalf("famiglie: %v", got)
	}
	if f := got[FamilyTest]; f.Outcome != "failed" || f.Checks != 2 {
		t.Errorf("test: %+v", f)
	}
	if f := got[FamilyBuild]; f.Outcome != "skipped" || f.Checks != 1 {
		t.Errorf("build: %+v", f)
	}
	if f := got[FamilyQuality]; f.Outcome != "" || f.Checks != 0 {
		t.Errorf("qualità: %+v", f)
	}
	if f := got[FamilySBOM]; f.Outcome != "passed" || !f.Artifact {
		t.Errorf("sbom: %+v", f)
	}
	if f := got[FamilyVuln]; f.Outcome != "" {
		t.Errorf("vulnerabilità: %+v", f)
	}
}
