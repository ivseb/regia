package rbac

import (
	"slices"
	"testing"
)

func TestMandatiSeparati(t *testing.T) {
	r := Rules{Mandates: true}
	for parent, child := range map[string]string{"portfolio.admin": "projects.plan", "architecture.write": "devsecops.admin", "process.admin": "requirements.admin"} {
		if !slices.Contains(Expand([]string{parent}), child) || slices.Contains(r.Permissions([]string{parent}), child) || !slices.Contains(r.Permissions([]string{parent, child}), child) {
			t.Errorf("mandato %s", child)
		}
	}
	if !slices.Contains(r.Permissions([]string{All}), All) {
		t.Fatal("amministratore")
	}
}
