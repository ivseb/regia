package strictjson

import (
	"strings"
	"testing"
)

func TestStrictDecode(t *testing.T) {
	for _, value := range []string{`{"extra":1}`, `{"child":{"wrong":true}}`, `{}{}`, `{}1`, `{} null`, `{"child":`} {
		var dst struct {
			Child struct {
				Value int `json:"value"`
			} `json:"child"`
		}
		if err := Decode(strings.NewReader(value), &dst); err == nil {
			t.Errorf("accepted %s", value)
		}
	}
	var dst struct {
		Value bool `json:"value"`
	}
	if err := Unmarshal([]byte(`{"value":true} `), &dst); err != nil || !dst.Value {
		t.Fatalf("valid object: %v", err)
	}
}
