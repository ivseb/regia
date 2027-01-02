package remedy

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestRenovateGroupsByManager(t *testing.T) {
	p := DefaultRenovatePolicy()
	var f RenovateFile
	if err := json.Unmarshal(RenderRenovate(p, "medium", nil), &f); err != nil {
		t.Fatal(err)
	}
	var groups int
	for _, r := range f.PackageRules {
		if r.GroupName == "" {
			continue
		}
		groups++
		if !strings.Contains(r.GroupName, "{{manager}}") || !strings.Contains(r.GroupSlug, "{{manager}}") || strings.Join(r.MatchUpdateTypes, ",") != "minor,patch" {
			t.Fatalf("unexpected group: %+v", r)
		}
	}
	if groups != 1 {
		t.Fatalf("got %d grouping rules", groups)
	}
	p.GroupNonMajor = false
	if strings.Contains(string(RenderRenovate(p, "medium", nil)), `"groupName"`) {
		t.Fatal("grouping still enabled")
	}
}

func TestRenovateRepositoryVersionLimits(t *testing.T) {
	data, err := os.ReadFile("../../../../renovate.json")
	if err != nil {
		t.Fatal(err)
	}
	current := string(data)
	p := DefaultRenovatePolicy()
	if got := string(renderRepositoryRenovate(p, "medium", nil, &current)); got != current {
		t.Fatalf("repository configuration differs from policy:\n%s", got)
	}
	limits := repositoryVersionLimits(&current)
	if len(limits) != 2 || limits[0].MatchFileNames[0] != "deploy/ocr/requirements.txt" || limits[0].MatchPackageNames[0] != "numpy" || limits[0].AllowedVersions != "<2.4" ||
		limits[1].MatchFileNames[0] != ".github/workflows/ci.yml" || limits[1].MatchPackageNames[0] != "actions/python-versions" || limits[1].AllowedVersions != "3.10.x" {
		t.Fatalf("missing compatibility limits: %+v", limits)
	}
	if strings.Contains(string(RenderRenovate(p, "medium", nil)), "allowedVersions") {
		t.Fatal("limits leaked to another repository")
	}
	locked := string(renderRepositoryRenovate(p, "critical", []string{"numpy"}, &current))
	if cmp := CompareRenovate([]byte(locked), &locked, p, []string{"numpy"}); cmp.Status != "aligned" || strings.Contains(locked, `"automerge": true`) {
		t.Fatalf("lost policy protections: %+v", cmp)
	}
}

func TestRenovateRejectsUnscopedAndMixedRules(t *testing.T) {
	current := `{"packageRules":[
 {"matchPackageNames":["numpy"],"allowedVersions":"<2.4"},
 {"matchPackageNames":["*"],"matchFileNames":["requirements.txt"],"allowedVersions":"<2.4"},
 {"matchPackageNames":["numpy"],"matchFileNames":["**/*.txt"],"allowedVersions":"<2.4"},
 {"matchPackageNames":["numpy"],"matchFileNames":["requirements.txt"],"allowedVersions":"<2.4","automerge":true},
 {"matchPackageNames":["numpy"],"matchFileNames":["requirements.txt"],"allowedVersions":"<2.4","matchCurrentVersion":"1.x"}
 ]}`
	if limits := repositoryVersionLimits(&current); len(limits) != 0 {
		t.Fatalf("unexpected local rules: %+v", limits)
	}
}
