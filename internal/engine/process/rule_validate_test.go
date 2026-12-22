package process

import (
	"errors"
	"testing"

	"regia/internal/engine/core"
)

// Le regole non valide producono problemi con un code specifico, che la pubblicazione restituisce.
func TestRuleProblemCodes(t *testing.T) {
	w := &core.Workflow{
		Initial:     "Nuova",
		Phases:      []core.Phase{{Name: "Nuova", Category: "todo"}, {Name: "Fine", Category: "done"}},
		Transitions: []core.Transition{{From: []string{"Nuova"}, To: "Fine"}},
		Rules: []core.Rule{
			{Key: "Maiuscola", Name: "x", On: "create", Actions: []core.Action{{Kind: "assign_role", Role: "r", Group: "g"}}},
			{Key: "a", Name: "x", On: "enter:Inesistente", When: "((", Actions: []core.Action{{Kind: "assign_role"}}},
			{Key: "b", Name: "x", On: "boh"},
			{Key: "b", Name: "x", On: "create", Actions: []core.Action{{Kind: ""}}},
		},
	}
	got := map[string]bool{}
	for _, p := range Validate(w) {
		if p.Code != "" {
			got[p.Code] = true
		}
	}
	for _, c := range []string{"key_invalid", "phase_unknown", "condition_invalid", "role_required", "target_required", "event_invalid", "no_actions", "key_duplicate", "kind_required"} {
		if !got["validation.rule."+c] {
			t.Errorf("manca il code validation.rule.%s (trovati %v)", c, got)
		}
	}
	err := RuleCodeError(Validate(w))
	var ve *core.ValidationError
	if !errors.As(err, &ve) || ve.Code == "" {
		t.Fatalf("errore senza code: %#v", err)
	}
}

func TestValidateNewEvents(t *testing.T) {
	w := &core.Workflow{
		Phases:      []core.Phase{{Name: "Aperta", Category: "todo"}, {Name: "Chiusa", Category: "done"}},
		Initial:     "Aperta",
		Transitions: []core.Transition{{From: []string{"Aperta"}, To: "Chiusa", Label: "Chiudi"}},
		Rules: []core.Rule{
			{Key: "a", Name: "a", On: "at:due:-30", Actions: []core.Action{{Kind: core.ActionComment, Params: map[string]string{"text": "x"}}}},
			{Key: "b", Name: "b", On: "every:week:1", Actions: []core.Action{{Kind: core.ActionNotify, Params: map[string]string{"message": "x", "followers": "true"}}}},
			{Key: "c", Name: "c", On: "change:priorita", Actions: []core.Action{{Kind: core.ActionSetField, Params: map[string]string{"field": "titolo", "value": "x"}}}},
			{Key: "d", Name: "d", On: "every:month", Actions: []core.Action{{Kind: core.ActionWebhook, Params: map[string]string{"webhook": "x"}}}},
		},
	}
	var codes []string
	for _, p := range Validate(w) {
		if p.Level == "error" {
			codes = append(codes, p.Path+" "+p.Code)
		}
	}
	if len(codes) != 1 || codes[0] != "rules[3].on validation.rule.event_invalid" {
		t.Fatalf("problemi: %v", codes)
	}
}
