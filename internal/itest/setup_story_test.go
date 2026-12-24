//go:build devtools

package itest

import (
	"encoding/json"
	"regexp"
	"slices"
	"testing"
)

type storyOut struct {
	Chapters []struct {
		Key  string `json:"key"`
		Path []struct {
			Name     string `json:"name"`
			Approval bool   `json:"approval"`
		} `json:"path"`
		Approval *struct {
			Rules struct {
				Rules []any `json:"rules"`
			} `json:"rules"`
		} `json:"approval"`
		Opinions  []any `json:"opinions"`
		Fields    []any `json:"fields"`
		Documents []any `json:"documents"`
		Gates     []any `json:"gates"`
		Facts     []struct {
			Key string `json:"key"`
		} `json:"facts"`
	} `json:"chapters"`
	Bodies  []string `json:"bodies"`
	Offices []string `json:"offices"`
}

func storyOf(t *testing.T, out map[string]any) (storyOut, []string) {
	t.Helper()
	raw, err := json.Marshal(out["story"])
	if err != nil {
		t.Fatal(err)
	}
	var st storyOut
	if err := json.Unmarshal(raw, &st); err != nil {
		t.Fatal(err)
	}
	keys := []string{}
	for _, c := range st.Chapters {
		keys = append(keys, c.Key)
	}
	return st, keys
}

// L'anteprima racconta il lavoro della scelta, e dopo la conferma il racconto è lo stesso.
func TestSetupStoryFollowsTheChoice(t *testing.T) {
	all := []string{"request", "project", "release", "incident", "risk"}
	for _, c := range []struct {
		choice, query   string
		chapters        []string
		thresholds      int // casi di «chi approva» della richiesta
		bodies, offices bool
	}{
		{"regulated", "&finance=true", all, 3, true, true},
		{"standard", "", all, 1, false, false},
		{"team", "&board_key=HL&team_name=Home+lab", []string{"work"}, 0, false, false},
	} {
		t.Run(c.choice, func(t *testing.T) {
			a := newBareEnv(t)
			pre := a.admin.do("GET", startPath+"?choice="+c.choice+c.query, nil, 200)
			st, keys := storyOf(t, pre)
			if !slices.Equal(keys, c.chapters) {
				t.Fatalf("capitoli: %v", keys)
			}
			if (len(st.Bodies) > 0) != c.bodies || (len(st.Offices) > 0) != c.offices {
				t.Errorf("comitati %v, uffici %v", st.Bodies, st.Offices)
			}
			first := st.Chapters[0]
			if len(first.Path) == 0 {
				t.Error("percorso vuoto")
			}
			if c.thresholds > 0 {
				if first.Approval == nil || len(first.Approval.Rules.Rules) != c.thresholds {
					t.Errorf("chi approva la richiesta: %+v", first.Approval)
				}
				if !slices.ContainsFunc(first.Path, func(p struct {
					Name     string `json:"name"`
					Approval bool   `json:"approval"`
				}) bool {
					return p.Approval
				}) {
					t.Error("nessuna fase con approvazione")
				}
			}
			namedConditions(t, st)
			body := map[string]any{"choice": c.choice, "finance": c.choice == "regulated"}
			if c.choice == "team" {
				body["board_key"], body["team_name"] = "HL", "Home lab"
			}
			after, _ := storyOf(t, a.admin.do("POST", startPath, body, 201))
			b1, _ := json.Marshal(withoutIDs(st))
			b2, _ := json.Marshal(withoutIDs(after))
			if string(b1) != string(b2) {
				t.Errorf("il racconto cambia dopo la conferma:\n%s\n%s", b1, b2)
			}
		})
	}
}

var conditionKey = regexp.MustCompile(`([a-z][a-z_]*): `)

// namedConditions controlla che ogni dato citato da una condizione abbia un nome: senza, a schermo resta la chiave.
func namedConditions(t *testing.T, st storyOut) {
	t.Helper()
	for _, c := range st.Chapters {
		raw, _ := json.Marshal([]any{c.Opinions, c.Documents, c.Approval})
		for _, m := range conditionKey.FindAllStringSubmatch(string(raw), -1) {
			if !slices.ContainsFunc(c.Facts, func(f struct {
				Key string `json:"key"`
			}) bool {
				return f.Key == m[1]
			}) {
				t.Errorf("%s: il dato %q di una condizione non ha nome", c.Key, m[1])
			}
		}
	}
}

// withoutIDs toglie ciò che cambia tra l'anteprima annullata e l'applicazione: gli approvatori citano oggetti appena nati.
func withoutIDs(st storyOut) storyOut {
	for i := range st.Chapters {
		if a := st.Chapters[i].Approval; a != nil {
			a.Rules.Rules = make([]any, len(a.Rules.Rules))
		}
	}
	return st
}
