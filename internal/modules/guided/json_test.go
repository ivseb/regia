package guided

import (
	"encoding/json"
	"testing"
)

// Le righe dell'elenco mantengono le chiavi di prima: «source» sparisce se vuoto, «via» anche.
func TestRowsJSONContract(t *testing.T) {
	b, _ := json.Marshal(Summary{ID: "d", Title: "t", Stage: "idea", Owner: "Ada"})
	if string(b) != `{"id":"d","title":"t","stage":"idea","owner":"Ada","at":"0001-01-01T00:00:00Z","published":false}` {
		t.Fatal(string(b))
	}
	b, _ = json.Marshal(Match{App: "A", Code: "C", Key: "K", Capability: "X", Confirmed: true})
	if string(b) != `{"app":"A","code":"C","key":"K","capability":"X","recorded":true}` {
		t.Fatal(string(b))
	}
}

// Le risposte di una bozza assente restano una mappa nulla; quelle presenti passano per il JSON.
func TestAnswersRoundTrip(t *testing.T) {
	if m, err := answersOf(nil); err != nil || m != nil {
		t.Fatalf("%v %v", m, err)
	}
	raw, err := answersJSON(map[string]string{"idea": "x"})
	if err != nil || string(raw) != `{"idea":"x"}` {
		t.Fatalf("%s %v", raw, err)
	}
	if raw, _ := answersJSON(nil); raw != nil {
		t.Fatal("una mappa nulla deve restare NULL")
	}
}
