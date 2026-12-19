//go:build devtools

package itest

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/notify"
	"regia/internal/platform/db"
)

// Un avviso già in coda per l'email, su un oggetto che diventa riservato prima dell'invio, non parte per chi
// resta fuori dal pubblico e sparisce anche dall'elenco delle notifiche; chi è nel pubblico lo riceve.
func TestScenarioQueuedNoticeDroppedWhenObjectBecomesConfidential(t *testing.T) {
	e := newTodoEnv(t)
	notify.EnableEmail(true)
	defer notify.EnableEmail(false)
	ctx := context.Background()
	u := e.users
	id := u["req"].do("POST", "/api/v1/demand/requests", map[string]any{"title": "Fusione societaria", "sponsor_id": u["spo"].member}, http.StatusCreated)["id"].(string)

	// Due persone con accesso in lettura ricevono l'avviso, che finisce nella coda delle email.
	err := testDB.InTenant(ctx, e.ten.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		_, err := notify.Emit(ctx, tx, notify.Notice{Kind: notify.KindComment, ElementID: id,
			Members: []string{u["altro"].member, u["spo"].member}, Payload: map[string]any{"text": "bozza dell'accordo"}})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	var queued int
	if err := testDB.Owner.QueryRow(ctx, `select count(*) from outbox_events where tenant_id = $1 and kind = 'notification.email' and dispatched_at is null`,
		e.ten.TenantID).Scan(&queued); err != nil || queued < 2 {
		t.Fatalf("avvisi in coda: %d (%v)", queued, err)
	}

	// Prima dell'invio l'oggetto diventa riservato e il pubblico è solo lo sponsor.
	u["admin"].do("PUT", "/api/v1/elements/"+id+"/confidential", map[string]any{"on": true, "members": []string{u["spo"].member}}, http.StatusOK)

	mail := &fakeMail{}
	mailer := notify.NewMailer(testDB, mail, time.Minute, "https://regia.example", slog.New(slog.NewTextHandler(io.Discard, nil)))
	if _, err := mailer.RunOnce(ctx); err != nil {
		t.Fatal(err)
	}
	var toSponsor bool
	for _, m := range mail.sent {
		to := strings.SplitN(m, "\n", 2)[0]
		if to == "altro@"+e.slug+".test" {
			t.Fatalf("email a chi è fuori dal pubblico: %s", m)
		}
		toSponsor = toSponsor || to == "spo@"+e.slug+".test"
	}
	if !toSponsor {
		t.Fatalf("lo sponsor, nel pubblico, deve ricevere l'avviso: %v", mail.sent)
	}
	for _, n := range u["altro"].do("GET", "/api/v1/notifications", nil, http.StatusOK)["items"].([]any) {
		if n.(map[string]any)["element_id"] == id {
			t.Fatalf("l'avviso resta nell'elenco di chi è fuori dal pubblico: %v", n)
		}
	}
}
