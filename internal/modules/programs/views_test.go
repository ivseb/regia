package programs

import (
	"encoding/json"
	"testing"
)

// Il documento di partenza è quello che compone il database; l'atteso è la serializzazione con chiavi
// in ordine alfabetico e azioni assenti rese come null, come prima della tipizzazione.
func TestDefectViewContract(t *testing.T) {
	in := `[{"id":"d1","ref":"BUG-1","program":"p1","team":"T","application":"A","headline":"h","observed":"o","expected":"e",
	"impact":"i","urgency":"u","severity":"low","stage":"reported","origin":"delivery","version":"","environment":"","revision":3,
	"technical":false,"verifier":false,"updates":[{"id":"u1","name":"N","action":"comment","message":"m","internal":false,"file":"","at":"2026-01-01T10:00:00.5+00:00"}]},
	{"id":"d2","ref":"BUG-2","program":"p1","team":"T","application":"A","headline":"h","observed":"o","expected":"e",
	"impact":"i","urgency":"u","severity":"low","stage":"reported","origin":"delivery","version":"","environment":"","revision":1,
	"technical":true,"verifier":false,"updates":[]}]`
	var list []DefectView
	if err := json.Unmarshal([]byte(in), &list); err != nil {
		t.Fatal(err)
	}
	list[1].Actions = append(list[1].Actions, "comment")
	got, err := json.Marshal(list)
	want := `[{"actions":null,"application":"A","environment":"","expected":"e","headline":"h","id":"d1","impact":"i","observed":"o","origin":"delivery","program":"p1","ref":"BUG-1","revision":3,"severity":"low","stage":"reported","team":"T","technical":false,"updates":[{"action":"comment","at":"2026-01-01T10:00:00.5+00:00","file":"","id":"u1","internal":false,"message":"m","name":"N"}],"urgency":"u","verifier":false,"version":""},` +
		`{"actions":["comment"],"application":"A","environment":"","expected":"e","headline":"h","id":"d2","impact":"i","observed":"o","origin":"delivery","program":"p1","ref":"BUG-2","revision":1,"severity":"low","stage":"reported","team":"T","technical":true,"updates":[],"urgency":"u","verifier":false,"version":""}]`
	if err != nil || string(got) != want {
		t.Errorf("%s (%v)", got, err)
	}
}

func TestSmallPayloadContract(t *testing.T) {
	cases := []struct {
		in   any
		want string
	}{
		{saveResult{After: json.RawMessage(`[ {"id": 1} ]`), Before: json.RawMessage(`[]`), ID: "p"}, `{"after":[{"id":1}],"before":[],"id":"p"}`},
		{defectNotice{Defect: "d"}, `{"_defect":"d"}`},
		{reasonPayload{Reason: "r"}, `{"reason":"r"}`},
	}
	for _, c := range cases {
		got, err := json.Marshal(c.in)
		if err != nil || string(got) != c.want {
			t.Errorf("%s (%v), atteso %s", got, err, c.want)
		}
	}
}
