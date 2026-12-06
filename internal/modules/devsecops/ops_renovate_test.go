package devsecops

import (
	"reflect"
	"testing"
)

// Gli input del workflow per l'azione renovate: il compito e, solo per approve, il ramo.
func TestOpsInputsRenovate(t *testing.T) {
	check := opsInputs(&opsTarget{kind: OpsRenovate, code: "OP-7", task: renovateCheck})
	if want := map[string]string{"regia_operation": "OP-7", "task": "check"}; !reflect.DeepEqual(check, want) {
		t.Fatalf("check: %v", check)
	}
	appr := opsInputs(&opsTarget{kind: OpsRenovate, code: "OP-8", task: renovateApprove, updateBranch: "renovate/kanidmd-1.x"})
	if want := map[string]string{"regia_operation": "OP-8", "task": "approve", "update_branch": "renovate/kanidmd-1.x"}; !reflect.DeepEqual(appr, want) {
		t.Fatalf("approve: %v", appr)
	}
	for _, ok := range []string{"renovate/kanidmd-1.x", "renovate/a_b.c-2"} {
		if !renovateBranchRe.MatchString(ok) {
			t.Fatalf("ramo valido rifiutato: %s", ok)
		}
	}
	for _, bad := range []string{"", "-x", "a b", "a;rm", "$(x)", "a`b`"} {
		if renovateBranchRe.MatchString(bad) {
			t.Fatalf("ramo non valido accettato: %q", bad)
		}
	}
}
