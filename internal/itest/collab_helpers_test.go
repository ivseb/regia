//go:build devtools

// Aiuti per le prove di notifiche, avvisi in tempo reale e collaborazione.

package itest

import (
	"context"
	"errors"
	"net/http"
	"sync"
)

// kinds conta le notifiche per tipo (per un elemento, se key non è vuota).
func kinds(items []map[string]any, key string) map[string]int {
	out := map[string]int{}
	for _, it := range items {
		if key == "" || it["element_key"] == key {
			out[it["kind"].(string)]++
		}
	}
	return out
}

type fakeMail struct {
	mu   sync.Mutex
	sent []string // destinatario + oggetto + corpo
	fail bool
}

func (f *fakeMail) Send(_ context.Context, to, subject, body string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.fail {
		return errors.New("server SMTP non raggiungibile")
	}
	f.sent = append(f.sent, to+"\n"+subject+"\n"+body)
	return nil
}

// hasNotice dice se la persona ha una notifica del tipo e dell'evento indicati.
func hasNotice(u *user, kind, event string) bool {
	for _, it := range u.do("GET", "/api/v1/notifications", nil, http.StatusOK)["items"].([]any) {
		m := it.(map[string]any)
		if m["kind"] != kind {
			continue
		}
		if p, _ := m["payload"].(map[string]any); p != nil && p["event"] == event {
			return true
		}
	}
	return false
}
