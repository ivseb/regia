package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"time"
)

const (
	briefTimeout = 150 * time.Second
	briefPulse   = 8 * time.Second
)

// The provider may be silent for longer than the ordinary HTTP write deadline.
// Keep only this request alive and stop the actual model call on disconnect.
func (s *Server) streamBrief(w http.ResponseWriter, r *http.Request, timeout, pulse time.Duration, run func(context.Context, func(string)) (any, error)) {
	ctx, cancel := context.WithTimeout(r.Context(), timeout)
	defer cancel()
	rc := http.NewResponseController(w)
	_ = rc.SetWriteDeadline(time.Now().Add(timeout + 10*time.Second))
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store, no-transform")
	w.Header().Set("X-Accel-Buffering", "no")
	var mu sync.Mutex
	send := func(event string, v any) {
		mu.Lock()
		defer mu.Unlock()
		b, err := json.Marshal(v)
		if err != nil {
			cancel()
			return
		}
		if _, err = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, b); err != nil || rc.Flush() != nil {
			cancel()
		}
	}
	step := func(stage string) { send("step", map[string]string{"stage": stage}) }
	step("preparing")
	if ctx.Err() != nil {
		return
	}
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		ticker := time.NewTicker(pulse)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				step("heartbeat")
			}
		}
	}()
	res, err := run(ctx, step)
	cancel()
	<-stopped
	if r.Context().Err() != nil {
		return
	}
	if ctx.Err() == context.DeadlineExceeded {
		send("error", struct {
			Code   string `json:"code"`
			Status int    `json:"status"`
		}{"ai.brief_timeout", http.StatusGatewayTimeout})
		return
	}
	if err != nil {
		rec := httptest.NewRecorder()
		s.AiError(rec, r, err)
		var problem map[string]any
		if json.Unmarshal(rec.Body.Bytes(), &problem) != nil || problem == nil {
			problem = map[string]any{"status": rec.Code}
		}
		send("error", problem)
		return
	}
	send("done", res)
}
