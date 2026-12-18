//go:build devtools

package itest

import (
	"net/http"
	"testing"
)

func accessOn(t *testing.T, admin *user, ref string, actor *user) map[string]any {
	t.Helper()
	r := admin.do("GET", "/api/v1/admin/object-access/"+ref+"?member_id="+actor.member, nil, http.StatusOK)
	rows := cList(r["items"])
	if len(rows) != 1 {
		t.Fatalf("diagnosi mancante per %s", ref)
	}
	return cObj(rows[0])
}

func assertChannel(t *testing.T, admin *user, ref string, actor *user, key string, want bool) {
	t.Helper()
	x := accessOn(t, admin, ref, actor)
	if cObj(cObj(x["channels"])[key])["allowed"] != want {
		t.Fatalf("canale %s per %s, atteso %v: %v", key, ref, want, x)
	}
}
