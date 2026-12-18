package rbac

import (
	"slices"
	"testing"
)

func TestSeparateMandates(t *testing.T) {
	r := Rules{Mandates: true}
	for parent, child := range map[string]string{"portfolio.admin": "projects.plan", "process.admin": "requirements.admin"} {
		if !slices.Contains(Expand([]string{parent}), child) || slices.Contains(r.Permissions([]string{parent}), child) || !slices.Contains(r.Permissions([]string{parent, child}), child) {
			t.Errorf("mandato %s", child)
		}
	}
	for _, mode := range []Rules{{}, r} {
		if slices.Contains(mode.Permissions([]string{ArchWrite}), DevsecopsAdmin) || !slices.Contains(mode.Permissions([]string{ArchWrite, DevsecopsAdmin}), DevsecopsAdmin) {
			t.Fatal("DevSecOps richiede mandato esplicito")
		}
	}
	if !slices.Contains(r.Permissions([]string{All}), All) {
		t.Fatal("amministratore")
	}
}
