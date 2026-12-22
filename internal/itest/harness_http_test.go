//go:build devtools

// Client HTTP di prova con la sessione di una persona, accesso e letture delle risposte, condivisi da tutte le aree.

package itest

import (
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/cookiejar"
	"strings"
	"testing"
)

func anonClient(t *testing.T, base string) *user {
	jar, _ := cookiejar.New(nil)
	return &user{t: t, base: base, c: &http.Client{Jar: jar}}
}

func bearerStatus(t *testing.T, base, token, path string) int {
	req, _ := http.NewRequest("GET", base+path, nil)
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	return resp.StatusCode
}

func errCode(t *testing.T, u *user, method, path string, body any, want int) string {
	t.Helper()
	c, _ := u.do(method, path, body, want)["code"].(string)
	return c
}

// withReason è do con la motivazione d'ufficio nell'intestazione, come fa il client dopo averla chiesta.
func (u *user) withReason(method, path string, body any, reason string, want int) {
	u.t.Helper()
	b, _ := json.Marshal(body)
	req, _ := http.NewRequest(method, u.base+path, strings.NewReader(string(b)))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Regia-Reason", reason)
	resp, err := u.c.Do(req)
	if err != nil {
		u.t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != want {
		u.t.Fatalf("%s %s: %d, atteso %d", method, path, resp.StatusCode, want)
	}
}

// user è un client HTTP con la propria sessione.
type user struct {
	t      *testing.T
	base   string
	c      *http.Client
	member string
}

// upload invia un file in multipart; restituisce il JSON della risposta.
func (u *user) upload(path, name string, content []byte, commentID string, wantStatus int) map[string]any {
	u.t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	if commentID != "" {
		_ = mw.WriteField("comment_id", commentID)
	}
	fw, _ := mw.CreateFormFile("file", name)
	_, _ = fw.Write(content)
	_ = mw.Close()
	req, _ := http.NewRequest("POST", u.base+path, &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	resp, err := u.c.Do(req)
	if err != nil {
		u.t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != wantStatus {
		u.t.Fatalf("upload %s: stato %d, atteso %d: %s", name, resp.StatusCode, wantStatus, raw)
	}
	out := map[string]any{}
	_ = json.Unmarshal(raw, &out)
	return out
}

func (u *user) do(method, path string, body any, wantStatus int) map[string]any {
	u.t.Helper()
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, u.base+path, rd)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := u.c.Do(req)
	if err != nil {
		u.t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != wantStatus {
		u.t.Fatalf("%s %s: stato %d, atteso %d: %s", method, path, resp.StatusCode, wantStatus, raw)
	}
	out := map[string]any{}
	if len(raw) > 0 && raw[0] == '{' {
		_ = json.Unmarshal(raw, &out)
	}
	return out
}

// get restituisce stato, intestazioni e corpo grezzo.
func (u *user) get(path string) (int, http.Header, []byte) {
	u.t.Helper()
	resp, err := u.c.Get(u.base + path)
	if err != nil {
		u.t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, resp.Header, raw
}

func login(t *testing.T, base, email, password string) *user {
	jar, _ := cookiejar.New(nil)
	u := &user{t: t, base: base, c: &http.Client{Jar: jar}}
	me := u.do("POST", "/api/v1/auth/login", map[string]string{"email": email, "password": password}, http.StatusOK)
	u.member = me["active_tenant"].(map[string]any)["member_id"].(string)
	return u
}

func state(t *testing.T, u *user, key string) string {
	t.Helper()
	d := u.do("GET", "/api/v1/elements/"+key, nil, http.StatusOK)
	return d["element"].(map[string]any)["state"].(string)
}

func (u *user) notes() []map[string]any {
	u.t.Helper()
	var out []map[string]any
	for _, it := range u.do("GET", "/api/v1/notifications", nil, http.StatusOK)["items"].([]any) {
		out = append(out, it.(map[string]any))
	}
	return out
}

// raw esegue una richiesta e restituisce il corpo così com'è.
func (u *user) raw(path string, wantStatus int) string {
	u.t.Helper()
	resp, err := u.c.Get(u.base + path)
	if err != nil {
		u.t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != wantStatus {
		u.t.Fatalf("GET %s: stato %d, atteso %d: %s", path, resp.StatusCode, wantStatus, b)
	}
	return string(b)
}

func (u *user) unread() int {
	u.t.Helper()
	return int(u.do("GET", "/api/v1/notifications/count", nil, http.StatusOK)["unread"].(float64))
}

func urlq(s string) string {
	r := strings.NewReplacer(" ", "%20", ":", "%3A", ",", "%2C")
	return r.Replace(s)
}

// doRaw esegue la richiesta senza verificare lo stato (per leggere i messaggi di errore).
func (u *user) doRaw(method, path string, body any) rawResp {
	u.t.Helper()
	var rd *strings.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = strings.NewReader(string(b))
	} else {
		rd = strings.NewReader("")
	}
	req, _ := http.NewRequest(method, u.base+path, rd)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := u.c.Do(req)
	if err != nil {
		u.t.Fatal(err)
	}
	defer resp.Body.Close()
	buf := new(strings.Builder)
	b := make([]byte, 4096)
	for {
		n, err := resp.Body.Read(b)
		buf.Write(b[:n])
		if err != nil {
			break
		}
	}
	return rawResp{status: resp.StatusCode, body: buf.String()}
}

// importZip invia lo zip in multipart (campi file, parent, dry).
func (u *user) importZip(path string, data []byte, dry bool, parent string, wantStatus int) map[string]any {
	u.t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	if dry {
		_ = mw.WriteField("dry", "1")
	}
	if parent != "" {
		_ = mw.WriteField("parent", parent)
	}
	fw, _ := mw.CreateFormFile("file", "import.zip")
	_, _ = fw.Write(data)
	_ = mw.Close()
	req, _ := http.NewRequest("POST", u.base+path, &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	resp, err := u.c.Do(req)
	if err != nil {
		u.t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != wantStatus {
		u.t.Fatalf("import %s: stato %d, atteso %d: %s", path, resp.StatusCode, wantStatus, raw)
	}
	out := map[string]any{}
	_ = json.Unmarshal(raw, &out)
	return out
}

type rawResp struct {
	status int
	body   string
}

func (r rawResp) expect(t *testing.T, status int) {
	t.Helper()
	if r.status != status {
		t.Fatalf("stato %d, atteso %d: %s", r.status, status, r.body)
	}
}

func errorCode(r rawResp) string {
	var p struct{ Code string }
	_ = json.Unmarshal([]byte(r.body), &p)
	return p.Code
}

// browser segue i redirect a mano, per vedere ogni passaggio.
func browser() *http.Client {
	jar, _ := cookiejar.New(nil)
	return &http.Client{Jar: jar, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

func status(t *testing.T, c *http.Client, u string) int {
	t.Helper()
	resp, err := c.Get(u)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	return resp.StatusCode
}

// bearerDo fa una richiesta con un token API, senza cookie.
func bearerDo(t *testing.T, base, token, method, path string, body any, want int) map[string]any {
	t.Helper()
	u := &user{t: t, base: base, c: &http.Client{Transport: bearerTransport(token)}}
	return u.do(method, path, body, want)
}

type bearerTransport string

func (b bearerTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+string(b))
	return http.DefaultTransport.RoundTrip(r)
}
