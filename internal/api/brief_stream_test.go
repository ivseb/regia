package api

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"regia/internal/ai"
)

func TestBriefStream(t *testing.T) {
	for _, tc := range []struct {
		name  string
		want  []string
		never []string
	}{
		{"done", []string{"preparing", "generating", "validating", "event: done"}, []string{"event: error"}},
		{"deadline", []string{"heartbeat", "event: error", "ai.brief_timeout"}, []string{"event: done"}},
		{"cancellation", []string{"preparing"}, []string{"event: done", "event: error"}},
		{"disabled", []string{"event: error", "ai.disabled"}, []string{"event: done", "generating"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			r := httptest.NewRequestWithContext(ctx, "POST", "/api/v1/ai/brief", nil)
			timeout := time.Second
			if tc.name == "deadline" {
				timeout = 120 * time.Millisecond
			}
			new(Server).streamBrief(w, r, timeout, 10*time.Millisecond, func(ctx context.Context, step func(string)) (any, error) {
				switch tc.name {
				case "deadline":
					<-ctx.Done()
					return nil, ctx.Err()
				case "disabled":
					return nil, ai.ErrDisabled
				case "cancellation":
					cancel()
					<-ctx.Done()
					return nil, ctx.Err()
				}
				step("generating")
				step("validating")
				return map[string]string{"answer": "ok"}, nil
			})
			if !w.Flushed || w.Header().Get("Content-Type") != "text/event-stream" {
				t.Fatal("missing stream")
			}
			body := w.Body.String()
			for _, want := range tc.want {
				if !strings.Contains(body, want) {
					t.Fatalf("missing %s: %s", want, body)
				}
			}
			for _, bad := range tc.never {
				if strings.Contains(body, bad) {
					t.Fatalf("unexpected %s: %s", bad, body)
				}
			}
		})
	}
}
