package audit

import (
	"encoding/json"
	"testing"
)

func TestEventPayload(t *testing.T) {
	type amount struct {
		Value  int64  `json:"value"`
		Token  string `json:"api_token,omitempty"`
		Active bool   `json:"active"`
	}
	const large int64 = 9007199254740993
	data := amount{Value: large, Token: "original"}
	original := map[string]any{"value": large, "api_token": "original", "active": false}
	ctx := WithExtra(t.Context(), "restored_from_seq", 12)
	ctx = WithExtra(ctx, "api_token", "extra")
	ctx = WithAPIToken(ctx, "token-id")
	ctx = WithOAuthGrant(ctx, "grant-id")
	ctx = WithImpersonator(ctx, "actor-id")
	for _, in := range []any{data, original} {
		payload, err := eventPayload(ctx, in)
		if err != nil {
			t.Fatal(err)
		}
		b, err := json.Marshal(payload)
		if err != nil {
			t.Fatal(err)
		}
		const want = `{"active":false,"api_token":"token-id","impersonated_by":"actor-id","oauth_grant":"grant-id","restored_from_seq":12,"value":9007199254740993}`
		if string(b) != want {
			t.Errorf("%s", b)
		}
	}
	if original["api_token"] != "original" || len(original) != 3 {
		t.Fatal("modified payload")
	}
	plain, err := eventPayload(t.Context(), data)
	if err != nil || plain != data {
		t.Fatalf("%v %v", plain, err)
	}
}

func TestEventPayloadRejectsInvalidExtraMerge(t *testing.T) {
	ctx := WithExtra(t.Context(), "restored_from_seq", 12)
	for _, value := range []any{[]int{1}, make(chan int)} {
		if _, err := eventPayload(ctx, value); err == nil {
			t.Fatalf("invalid payload %T", value)
		}
	}
}
