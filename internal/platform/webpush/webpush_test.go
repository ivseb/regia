package webpush

import (
	"context"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func raw(t *testing.T, s string) []byte {
	t.Helper()
	b, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// L'esempio pubblicato nella sezione 5 della RFC 8291: se il risultato è identico, ogni browser sa decifrarlo.
func TestEncryptMatchesThePublishedExample(t *testing.T) {
	ephemeral, err := ecdh.P256().NewPrivateKey(raw(t, "yfWPiYE-n46HLnH0KqZOF1fJJU3MYrct3AELtAQ-oRw"))
	if err != nil {
		t.Fatal(err)
	}
	d := Device{
		P256dh: raw(t, "BCVxsr7N_eNgVRqvHtD0zTZsEc6-VV-JvLexhqUzORcxaOzi6-AYWXvTBHm4bjyPjs7Vd8pZGH6SRpkNtoIAiw4"),
		Auth:   raw(t, "BTBZMqHH6r4Tts7J_aSIgg"),
	}
	got, err := encrypt(d, []byte("When I grow up, I want to be a watermelon"), ephemeral, raw(t, "DGv6ra1nlYgDCS1FRnbzlw"))
	if err != nil {
		t.Fatal(err)
	}
	want := "DGv6ra1nlYgDCS1FRnbzlwAAEABBBP4z9KsN6nGRTbVYI_c7VJSPQTBtkgcy27mlmlMoZIIgDll6e3vCYLocInmYWAmS6TlzAC8wEqKK6PBru3jl7A_yl95bQpu6cVPTpK4Mqgkf1CXztLVBSt2Ks3oZwbuwXPXLWyouBWLVWGNWQexSgSxsj_Qulcy4a-fN"
	if g := base64.RawURLEncoding.EncodeToString(got); g != want {
		t.Fatalf("got  %s\nwant %s", g, want)
	}
}

func TestOnlyKnownServicesAreAllowed(t *testing.T) {
	for endpoint, want := range map[string]string{
		"https://fcm.googleapis.com/fcm/send/abc":                  "google",
		"https://wns2-par02p.notify.windows.com/w/?token=x":        "microsoft",
		"https://web.push.apple.com/abc":                           "apple",
		"https://updates.push.services.mozilla.com:443/wpush/v2/x": "mozilla",
		"http://fcm.googleapis.com/x":                              "",
		"https://fcm.googleapis.com:8443/x":                        "",
		"https://fcm.googleapis.com@169.254.169.254/x":             "",
		"https://evilnotify.windows.com/x":                         "",
		"https://.notify.windows.com/x":                            "",
		"https://fcm.googleapis.com.example.test/x":                "",
		"https://127.0.0.1/x":                                      "",
		"":                                                         "",
	} {
		if s, _ := ServiceOf(endpoint); s.Key != want {
			t.Errorf("%q: got %q, want %q", endpoint, s.Key, want)
		}
	}
}

func testDevice(t *testing.T, endpoint string) Device {
	t.Helper()
	k, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	auth := make([]byte, 16)
	_, _ = rand.Read(auth)
	return Device{Endpoint: endpoint, P256dh: k.PublicKey().Bytes(), Auth: auth}
}

func TestSendSignsForTheServiceAndReadsItsAnswer(t *testing.T) {
	status := http.StatusCreated
	var header http.Header
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		header = r.Header.Clone()
		w.WriteHeader(status)
	}))
	defer srv.Close()
	seed := sha256.Sum256([]byte("seme di prova"))
	c, err := New(seed[:], "https://regia.example.test", srv.Client())
	if err != nil {
		t.Fatal(err)
	}
	again, err := New(seed[:], "", srv.Client())
	if err != nil || again.PublicKey() != c.PublicKey() {
		t.Fatalf("lo stesso segreto deve dare la stessa chiave: %v", err)
	}
	d := testDevice(t, srv.URL+"/device")
	if err := c.Send(context.Background(), d, Message{Body: []byte("x")}); !errors.Is(err, ErrEndpoint) {
		t.Fatalf("un indirizzo fuori elenco si rifiuta: %v", err)
	}
	c.AllowEndpoints(func(e string) bool { return strings.HasPrefix(e, srv.URL) })
	if err := c.Send(context.Background(), d, Message{Body: []byte("x"), TTL: time.Hour, Urgent: true}); err != nil {
		t.Fatal(err)
	}
	if header.Get("TTL") != "3600" || header.Get("Urgency") != "high" || header.Get("Content-Encoding") != "aes128gcm" {
		t.Fatalf("intestazioni: %v", header)
	}
	checkToken(t, header.Get("Authorization"), srv.URL)

	for code, want := range map[int]struct{ gone, temporary bool }{
		http.StatusGone: {gone: true}, http.StatusNotFound: {gone: true}, http.StatusForbidden: {},
		http.StatusTooManyRequests: {temporary: true}, http.StatusBadGateway: {temporary: true},
	} {
		status = code
		err := c.Send(context.Background(), d, Message{Body: []byte("x")})
		if err == nil || errors.Is(err, ErrGone) != want.gone || Temporary(err) != want.temporary {
			t.Errorf("%d: %v (temporaneo %v)", code, err, Temporary(err))
		}
	}
	srv.Close()
	if err := c.Send(context.Background(), d, Message{Body: []byte("x")}); err == nil || !Temporary(err) || strings.Contains(err.Error(), "/device") {
		t.Errorf("servizio irraggiungibile: %v", err)
	}
}

func checkToken(t *testing.T, authorization, audience string) {
	t.Helper()
	token, key, ok := strings.Cut(strings.TrimPrefix(authorization, "vapid t="), ", k=")
	parts := strings.Split(token, ".")
	if !ok || len(parts) != 3 {
		t.Fatalf("Authorization: %q", authorization)
	}
	public, err := ecdsa.ParseUncompressedPublicKey(elliptic.P256(), raw(t, key))
	if err != nil {
		t.Fatal(err)
	}
	digest, sig := sha256.Sum256([]byte(parts[0]+"."+parts[1])), raw(t, parts[2])
	if !ecdsa.Verify(public, digest[:], new(big.Int).SetBytes(sig[:32]), new(big.Int).SetBytes(sig[32:])) {
		t.Fatal("firma non valida")
	}
	var claims struct {
		Aud, Sub string
		Exp      int64
	}
	if err := json.Unmarshal(raw(t, parts[1]), &claims); err != nil {
		t.Fatal(err)
	}
	if left := time.Until(time.Unix(claims.Exp, 0)); claims.Aud != audience || claims.Sub != "https://regia.example.test" || left <= 0 || left > 24*time.Hour {
		t.Fatalf("contenuto: %+v", claims)
	}
}
