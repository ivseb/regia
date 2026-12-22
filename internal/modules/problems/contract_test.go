package problems

import (
	"encoding/json"
	"testing"
	"time"
)

func TestLinkJSONContract(t *testing.T) {
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	by := "Ada"
	cases := map[string]struct {
		in   any
		want string
	}{
		"audit":   {problemAudit{Kind: "finding", Ref: "x"}, `{"kind":"finding","ref":"x"}`},
		"target":  {relationTarget{Target: "t"}, `{"target":"t"}`},
		"source":  {relationSource{Source: "s"}, `{"source":"s"}`},
		"link":    {Link{ID: "1", Action: "work_item", At: &at, By: &by}, `{"id":"1","action":"work_item","derived":false,"ref":"","label":"","status":"","at":"2026-01-02T03:04:05Z","by":"Ada"}`},
		"linknil": {Link{ID: "1"}, `{"id":"1","action":"","derived":false,"ref":"","label":"","status":"","at":null,"by":null}`},
		"origin":  {Origin{ID: "1"}, `{"id":"1","kind":"","ref":"","label":"","at":null,"by":null,"application":null}`},
	}
	for name, c := range cases {
		got, err := json.Marshal(c.in)
		if err != nil || string(got) != c.want {
			t.Errorf("%s: %s (%v), atteso %s", name, got, err, c.want)
		}
	}
}
