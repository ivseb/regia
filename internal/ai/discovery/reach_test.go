package discovery

import (
	"strings"
	"testing"
)

func TestSharedNamesFollowTheLinksOfArchitecture(t *testing.T) {
	core := NamesOf([]Repo{{Files: map[string]string{
		"Events.java":     "send(\"CLAIMS.STATUS\");\npublish('claims.status.changed');",
		"Routes.java":     "@Get(\"/claims/status\")",
		"EventsTest.java": "\"NOT.COUNTED\"",
		"README.md":       "CLAIMS.STATUS",
	}}})
	bus := NamesOf([]Repo{{Files: map[string]string{"route.xml": "<from uri=\"CLAIMS.STATUS\"/>", "min.js": strings.Repeat("x", nameWidth) + " CLAIMS.STATUS"}}})
	site := NamesOf([]Repo{{Files: map[string]string{"api.ts": "get(`/v2/claims/status`)\non('claims.status.changed')"}}})
	if bus["CLAIMS.STATUS"].lines != 1 || core["CLAIMS.STATUS"].lines != 1 {
		t.Fatal("note e file compressi non contano", bus, core)
	}
	got := SharedNames([]Names{core, bus, site}, func(i, j int) bool { return i+j == 1 })
	if len(got[0]) != 1 || got[0][0] != "con A2: «CLAIMS.STATUS» in Events.java:1" || len(got[1]) != 1 || len(got[2]) != 0 {
		t.Fatal(got)
	}
	got = SharedNames([]Names{core, bus, site}, func(int, int) bool { return true })
	if len(got[2]) != 2 {
		t.Fatal(got[2])
	}
}

func TestMeetingsShowTheLinksArchitectureLacks(t *testing.T) {
	app := func(text string) Names { return NamesOf([]Repo{{Files: map[string]string{"a.java": text}}}) }
	road := []Names{app("send(\"CLAIMS.STATUS.V2\"); MAX_FILE_SIZE; x('com.acme.claims')"), app("nothing")}
	beyond := []Names{app("MAX_FILE_SIZE; x('com.acme.claims')"), app("listen(\"CLAIMS.STATUS.V2\")")}
	got := Meetings(road, beyond)
	if len(got) != 1 || got[0] != (Meeting{Road: 0, Beyond: 1, Name: "CLAIMS.STATUS.V2"}) {
		t.Fatal(got)
	}
}

func TestReachVerdictNeedsALineThatShowsIt(t *testing.T) {
	b := newCodeBox([]Repo{{Name: "core", Files: map[string]string{"a.go": "one\ntwo"}}})
	b.read("a.go", 1, 1)
	got, ok := b.verdict(`{"verdict":"change","note":"Rifiuta gli stati nuovi.","answer":"…","evidence":[{"file":"a.go","line":1,"shows":"l'elenco"},{"file":"a.go","line":2,"shows":"mai letta"}],"links":[{"with":"Bus","how":"messaggi"},{"with":"","how":"x"}]}`)
	if !ok || got.Verdict != "change" || len(got.Evidence) != 1 || len(got.Links) != 1 {
		t.Fatal(got, ok)
	}
	if got, ok = b.verdict(`{"verdict":"change","note":"Forse.","evidence":[{"file":"a.go","line":2,"shows":"mai letta"}]}`); !ok || got.Verdict != "ask" {
		t.Fatal(got, ok)
	}
	if _, ok = b.verdict(`{"verdict":"maybe","note":"Forse."}`); ok {
		t.Fatal("esito sconosciuto accettato")
	}
}
