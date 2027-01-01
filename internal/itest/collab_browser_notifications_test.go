//go:build devtools

package itest

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/notify"
	"regia/internal/platform/db"
	"regia/internal/platform/webpush"
)

// fakeBrowser è un browser registrato: ha le chiavi per leggere ciò che gli arriva.
type fakeBrowser struct {
	key  *ecdh.PrivateKey
	auth []byte
}

func newFakeBrowser(t *testing.T) fakeBrowser {
	t.Helper()
	k, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	b := fakeBrowser{key: k, auth: make([]byte, 16)}
	_, _ = rand.Read(b.auth)
	return b
}

func (b fakeBrowser) subscription(endpoint, label string) map[string]any {
	enc := base64.RawURLEncoding
	return map[string]any{"endpoint": endpoint, "label": label, "p256dh": enc.EncodeToString(b.key.PublicKey().Bytes()), "auth": enc.EncodeToString(b.auth)}
}

func (b fakeBrowser) read(t *testing.T, body []byte) notify.Alert {
	t.Helper()
	salt, local, sealed := body[:16], body[21:86], body[86:]
	peer, err := ecdh.P256().NewPublicKey(local)
	if err != nil {
		t.Fatal(err)
	}
	shared, err := b.key.ECDH(peer)
	if err != nil {
		t.Fatal(err)
	}
	ikm, _ := hkdf.Key(sha256.New, shared, b.auth, "WebPush: info\x00"+string(b.key.PublicKey().Bytes())+string(local), 32)
	cek, _ := hkdf.Key(sha256.New, ikm, salt, "Content-Encoding: aes128gcm\x00", 16)
	nonce, _ := hkdf.Key(sha256.New, ikm, salt, "Content-Encoding: nonce\x00", 12)
	block, _ := aes.NewCipher(cek)
	gcm, _ := cipher.NewGCM(block)
	plain, err := gcm.Open(nil, nonce, sealed, nil)
	if err != nil {
		t.Fatalf("l'avviso non si decifra: %v", err)
	}
	var a notify.Alert
	if err := json.Unmarshal(plain[:len(plain)-1], &a); err != nil {
		t.Fatal(err)
	}
	return a
}

// fakePush è il servizio del browser: tiene ciò che riceve, per indirizzo.
type fakePush struct {
	*httptest.Server
	mu      sync.Mutex
	status  int
	answers []int
	got     map[string][][]byte
}

func newFakePush(t *testing.T) *fakePush {
	f := &fakePush{status: http.StatusCreated, got: map[string][][]byte{}}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		f.mu.Lock()
		defer f.mu.Unlock()
		status := f.status
		if len(f.answers) > 0 {
			status, f.answers = f.answers[0], f.answers[1:]
		}
		if status < 300 {
			f.got[r.URL.Path] = append(f.got[r.URL.Path], b)
		}
		w.WriteHeader(status)
	}))
	t.Cleanup(f.Close)
	return f
}

func (f *fakePush) take(path string) [][]byte {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := f.got[path]
	delete(f.got, path)
	return out
}

func (f *fakePush) answer(status int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.status = status
}

// Dopo queste risposte il servizio torna al suo stato abituale.
func (f *fakePush) answerNext(next ...int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.answers = next
}

// pushEnv: un'organizzazione con due persone, il servizio finto e il lavoro che consegna.
type pushEnv struct {
	*respEnv
	tenantID string
	service  *fakePush
	pusher   *notify.Pusher
}

func newPushEnv(t *testing.T) *pushEnv {
	e := &pushEnv{respEnv: newRespEnv(t, viewers("anna", "bruno")), service: newFakePush(t)}
	if err := testDB.Owner.QueryRow(context.Background(), `select id::text from tenants where slug = $1`, e.slug).Scan(&e.tenantID); err != nil {
		t.Fatal(err)
	}
	seed := make([]byte, 32)
	_, _ = rand.Read(seed)
	client, err := webpush.New(seed, "https://regia.example.test", e.service.Client())
	if err != nil {
		t.Fatal(err)
	}
	client.AllowEndpoints(func(s string) bool { return strings.HasPrefix(s, e.service.URL) })
	e.pusher = notify.NewPusher(testDB, client, time.Second, slog.New(slog.DiscardHandler))
	return e
}

func (e *pushEnv) exec(sql string, args ...any) {
	e.t.Helper()
	err := testDB.InTenant(context.Background(), e.tenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		_, err := tx.Exec(context.Background(), sql, args...)
		return err
	})
	if err != nil {
		e.t.Fatal(err)
	}
}

func (e *pushEnv) notify(member, kind string, n int) {
	e.t.Helper()
	e.exec(`insert into notifications (tenant_id, member_id, kind, payload)
		select app_tenant(), $1::uuid, $2, '{"title": "Titolo riservato"}'::jsonb from generate_series(1, $3::int)`, e.ids[member], kind, n)
}

func (e *pushEnv) run() int {
	e.t.Helper()
	n, err := e.pusher.RunOnce(context.Background())
	if err != nil {
		e.t.Fatal(err)
	}
	return n
}

// register registra il browser come farebbe la pagina e poi lo sposta sul servizio finto, che l'API non ammette.
func (e *pushEnv) register(u *user, b fakeBrowser, path string) {
	e.t.Helper()
	endpoint := "https://fcm.googleapis.com/fcm/send" + path
	u.do("PUT", "/api/v1/me/devices", b.subscription(endpoint, "Chrome su Windows"), http.StatusOK)
	e.exec(`update push_devices set endpoint = $1 where endpoint = $2`, e.service.URL+path, endpoint)
}

const devicesPath, pushSettingPath = "/api/v1/me/devices", "/api/v1/tenant/browser-notifications"

func TestBrowserNotificationsReachTheDevice(t *testing.T) {
	e := newPushEnv(t)
	anna, browser := e.as("anna"), newFakeBrowser(t)

	// Finché l'organizzazione non li accende, nessun dispositivo si registra; li accende solo chi amministra.
	anna.do("PUT", devicesPath, browser.subscription("https://fcm.googleapis.com/fcm/send/x", ""), http.StatusConflict)
	anna.do("PUT", pushSettingPath, map[string]any{"enabled": true}, http.StatusForbidden)
	e.adm.do("PUT", pushSettingPath, map[string]any{"enabled": true}, http.StatusOK)
	if e.countAudit("tenant.browser_notifications.update") != 1 {
		t.Fatal("la scelta deve restare nel registro")
	}
	anna.do("PUT", devicesPath, browser.subscription("https://169.254.169.254/latest", ""), http.StatusUnprocessableEntity)
	e.register(anna, browser, "/anna")

	// Senza dispositivo non si accoda niente; con il dispositivo parte solo ciò che aspetta la persona.
	e.notify("bruno", "approval", 1)
	e.notify("anna", "comment", 1)
	e.notify("anna", "approval", 1)
	if n := e.run(); n != 1 {
		t.Fatalf("avvisi consegnati: %d, atteso 1", n)
	}
	got := e.service.take("/anna")
	if len(got) != 1 {
		t.Fatalf("arrivati al servizio: %d", len(got))
	}
	a := browser.read(t, got[0])
	if a.Body != "Una firma aspetta la tua decisione." || a.ID == "" || a.URL != "/budget" || strings.Contains(string(got[0]), "riservato") {
		t.Fatalf("avviso: %+v", a)
	}

	// Tanti insieme diventano uno solo; quelli già letti non partono.
	e.notify("anna", "mention", 5)
	e.run()
	if got := e.service.take("/anna"); len(got) != 1 || browser.read(t, got[0]).Body != "Hai 5 nuovi avvisi." {
		t.Fatalf("raggruppamento: %d messaggi", len(got))
	}
	e.notify("anna", "mention", 1)
	anna.do("POST", "/api/v1/notifications/read-all", nil, http.StatusOK)
	if n := e.run(); n != 0 {
		t.Fatalf("un avviso già letto non si manda: %d", n)
	}

	// Il servizio in errore si riprova; il dispositivo che non esiste più si toglie.
	e.service.answer(http.StatusBadGateway)
	e.notify("anna", "mention", 1)
	e.run()
	if d := asObj(asList(anna.do("GET", devicesPath, nil, http.StatusOK)["devices"])[0]); d["failing"] != true {
		t.Fatalf("il dispositivo deve dire che l'ultimo avviso non è partito: %v", d)
	}
	e.exec(`update outbox_events set next_attempt_at = now() where dispatched_at is null`)
	e.service.answer(http.StatusCreated)
	if n := e.run(); n != 1 {
		t.Fatalf("dopo l'errore si riprova: %d", n)
	}
	e.service.answer(http.StatusGone)
	e.notify("anna", "mention", 1)
	e.run()
	if d := asList(anna.do("GET", devicesPath, nil, http.StatusOK)["devices"]); len(d) != 0 {
		t.Fatalf("dispositivo da togliere: %v", d)
	}
}

func TestBrowserNotificationPreferences(t *testing.T) {
	e := newPushEnv(t)
	anna := e.as("anna")
	const prefs = "/api/v1/me/notification-prefs"
	read := func() map[string]map[string]any {
		out := map[string]map[string]any{}
		for _, k := range asList(anna.do("GET", prefs, nil, http.StatusOK)["kinds"]) {
			out[asObj(k)["kind"].(string)] = asObj(k)
		}
		return out
	}
	start := read()
	if start["approval"]["push"] != true || start["approval"]["group"] != "waiting" || start["comment"]["push"] != false {
		t.Fatalf("in partenza: %v %v", start["approval"], start["comment"])
	}
	save := func(changes map[string]any) {
		kinds := []any{}
		for name, k := range read() {
			k["push"] = nil // chi non conosce il canale non lo cambia
			if v, ok := changes[name]; ok {
				k["push"] = v
			}
			kinds = append(kinds, k)
		}
		anna.do("PUT", prefs, map[string]any{"kinds": kinds}, http.StatusOK)
	}
	save(map[string]any{"approval": false, "comment": true})
	save(nil)
	if got := read(); got["approval"]["push"] != false || got["comment"]["push"] != true || got["mention"]["push"] != true {
		t.Fatalf("dopo il salvataggio: %v %v", got["approval"], got["comment"])
	}

	// La pagina aperta riceve gli stessi avvisi, anche se l'organizzazione non li manda fuori.
	e.notify("anna", "approval", 1)
	e.notify("anna", "comment", 1)
	items := asList(anna.do("GET", "/api/v1/me/alerts", nil, http.StatusOK)["items"])
	if len(items) != 1 || asObj(items[0])["body"] != "C'è un nuovo commento." {
		t.Fatalf("avvisi per la pagina aperta: %v", items)
	}
}

func TestADeviceBelongsToWhoIsSignedIn(t *testing.T) {
	e := newPushEnv(t)
	e.adm.do("PUT", pushSettingPath, map[string]any{"enabled": true}, http.StatusOK)
	anna, bruno, browser := e.as("anna"), e.as("bruno"), newFakeBrowser(t)
	sub := browser.subscription("https://fcm.googleapis.com/fcm/send/shared", "Computer in comune")
	list := asList(anna.do("PUT", devicesPath, sub, http.StatusOK)["devices"])
	id := asObj(list[0])["id"].(string)
	bruno.do("DELETE", devicesPath+"/"+id, nil, http.StatusNotFound)
	bruno.do("POST", devicesPath+"/"+id+"/test", nil, http.StatusNotFound)

	bruno.do("PUT", devicesPath, sub, http.StatusOK)
	if d := asList(anna.do("GET", devicesPath, nil, http.StatusOK)["devices"]); len(d) != 0 {
		t.Fatalf("il browser è passato a chi è entrato dopo: %v", d)
	}
	setting := e.adm.do("GET", pushSettingPath, nil, http.StatusOK)
	if setting["enabled"] != true || setting["devices"] != 1.0 || setting["people"] != 1.0 {
		t.Fatalf("riepilogo per chi amministra: %v", setting)
	}
	bruno.do("DELETE", devicesPath+"/"+id, nil, http.StatusNoContent)
}

// Un avviso arriva, il secondo incontra il servizio fermo, il terzo aspetta il giro successivo.
func TestBrowserNotificationsRetryOnlyMissingAlerts(t *testing.T) {
	e := newPushEnv(t)
	e.adm.do("PUT", pushSettingPath, map[string]any{"enabled": true}, http.StatusOK)
	browser := newFakeBrowser(t)
	e.register(e.as("anna"), browser, "/partial")
	e.notify("anna", "approval", 3)
	e.service.answerNext(http.StatusCreated, http.StatusServiceUnavailable)
	if n := e.run(); n != 1 {
		t.Fatalf("consegnati al primo giro: %d", n)
	}
	e.exec(`update outbox_events set next_attempt_at = now() where dispatched_at is null`)
	if n := e.run(); n != 2 {
		t.Fatalf("consegnati al secondo giro: %d", n)
	}
	seen := map[string]bool{}
	for _, body := range e.service.take("/partial") {
		seen[browser.read(t, body).ID] = true
	}
	if len(seen) != 3 {
		t.Fatalf("avvisi distinti: %d", len(seen))
	}
}

// Il riepilogo può comprendere un evento già all'ultimo tentativo accanto ad altri appena arrivati.
func TestBrowserNotificationsKeepSeparateRetryLimits(t *testing.T) {
	e := newPushEnv(t)
	e.adm.do("PUT", pushSettingPath, map[string]any{"enabled": true}, http.StatusOK)
	e.register(e.as("anna"), newFakeBrowser(t), "/many")
	e.notify("anna", "approval", 1)
	e.exec(`update outbox_events set attempts = 7 where kind = 'notification.push'`)
	e.notify("anna", "approval", 3)
	e.service.answer(http.StatusServiceUnavailable)
	e.run()
	e.exec(`update outbox_events set next_attempt_at = now() where dispatched_at is null`)
	e.service.answer(http.StatusCreated)
	if n := e.run(); n != 3 {
		t.Fatalf("avvisi nuovi da riprovare: attesi 3, ricevuti %d", n)
	}
}

// Se il secondo dispositivo li ha ricevuti tutti, non si riprova dopo il guasto del primo.
func TestBrowserNotificationsNeedOneSuccessfulDevicePerAlert(t *testing.T) {
	e := newPushEnv(t)
	e.adm.do("PUT", pushSettingPath, map[string]any{"enabled": true}, http.StatusOK)
	anna := e.as("anna")
	e.register(anna, newFakeBrowser(t), "/phone")
	e.register(anna, newFakeBrowser(t), "/pc")
	e.notify("anna", "approval", 3)
	e.service.answerNext(http.StatusCreated, http.StatusServiceUnavailable)
	if n := e.run(); n != 4 {
		t.Fatalf("consegnati al primo giro: %d", n)
	}
	e.exec(`update outbox_events set next_attempt_at = now() where dispatched_at is null`)
	if n := e.run(); n != 0 {
		t.Fatalf("avvisi duplicati: %d", n)
	}
}
