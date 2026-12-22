package ai

import (
	"encoding/json"
	"testing"

	"regia/internal/ai"
)

func sameJSON(t *testing.T, name string, got any, want map[string]any) {
	t.Helper()
	a, _ := json.Marshal(got)
	b, _ := json.Marshal(want)
	if string(a) != string(b) {
		t.Errorf("%s: %s, atteso %s", name, a, b)
	}
}

func TestResponseBodiesKeepMapContracts(t *testing.T) {
	sameJSON(t, "aiItems vuoto", aiItems[ai.Conversation]{Items: []ai.Conversation{}}, map[string]any{"items": []ai.Conversation{}})
	sameJSON(t, "aiItems nullo", aiItems[ai.LinkOutcome]{}, map[string]any{"items": []ai.LinkOutcome(nil)})
	var c *ai.Conversation
	sameJSON(t, "aiConversationBody", aiConversationBody{Conversation: c, Messages: []ai.ChatMessage{}},
		map[string]any{"conversation": c, "messages": []ai.ChatMessage{}})
	sameJSON(t, "aiSettingsBody", aiSettingsBody{Kinds: []aiKindView{}, Providers: []ai.ProviderRow{}, Features: ai.Features, Dev: true},
		map[string]any{"settings": ai.Settings{}, "providers": []ai.ProviderRow{}, "kinds": []aiKindView{}, "features": ai.Features, "budget": ai.Budget{}, "dev": true})
}
