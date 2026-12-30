package spa

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"regia/internal/api/shared"
)

func TestSPAPrecompressed(t *testing.T) {
	srv := Server{State: &shared.State{Web: fstest.MapFS{
		"index.html":          {Data: []byte("index")},
		"assets/app.js":       {Data: []byte("original")},
		"assets/app.js.gz":    {Data: []byte("compressed")},
		"assets/theme.css":    {Data: []byte("theme")},
		"assets/theme.css.gz": {Data: []byte("compressed")},
		"assets/other.js":     {Data: []byte("other")},
	}}}
	for _, tc := range []struct{ path, accept, encoding, body string }{
		{"/assets/app.js", "br, gzip, deflate", "gzip", "compressed"},
		{"/assets/app.js", "gzip;q=0, *", "", "original"},
		{"/assets/app.js", "GZIP;q=0.5", "gzip", "compressed"},
		{"/assets/app.js", "br", "", "original"},
		{"/assets/app.js", "", "", "original"},
		{"/assets/theme.css", "*", "gzip", "compressed"},
		{"/assets/other.js", "gzip", "", "other"},
		{"/profile", "gzip", "", "index"},
	} {
		for _, method := range []string{"GET", "HEAD"} {
			req := httptest.NewRequest(method, tc.path, nil)
			req.Header.Set("Accept-Encoding", tc.accept)
			w := httptest.NewRecorder()
			srv.Spa().ServeHTTP(w, req)
			h := w.Header()
			want := tc.body
			if method == "HEAD" && strings.HasPrefix(tc.path, "/assets/") {
				want = ""
			}
			if w.Code != http.StatusOK || h.Get("Content-Encoding") != tc.encoding || w.Body.String() != want {
				t.Errorf("%s %s (%s): %d %v %q", method, tc.path, tc.accept, w.Code, h, w.Body.String())
			}
			if strings.HasPrefix(tc.path, "/assets/") {
				if !strings.Contains(h.Get("Cache-Control"), "immutable") || h.Get("Vary") != "Accept-Encoding" {
					t.Errorf("%s: %v", tc.path, h)
				}
				if !strings.Contains(h.Get("Content-Type"), map[bool]string{true: "css", false: "javascript"}[strings.HasSuffix(tc.path, "css")]) {
					t.Errorf("MIME %s: %v", tc.path, h)
				}
			} else if h.Get("Cache-Control") != "no-cache" {
				t.Errorf("cache HTML: %v", h)
			}
		}
	}
}

func TestSPAManifest(t *testing.T) {
	srv := Server{State: &shared.State{Web: fstest.MapFS{
		"index.html":           {Data: []byte("index")},
		"manifest.webmanifest": {Data: []byte("{}")},
	}}}
	w := httptest.NewRecorder()
	srv.Spa().ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/manifest.webmanifest", nil))
	h := w.Header()
	if w.Code != http.StatusOK || w.Body.String() != "{}" {
		t.Fatalf("manifest: %d %q", w.Code, w.Body.String())
	}
	if h.Get("Content-Type") != "application/manifest+json" || h.Get("Cache-Control") != "no-cache" {
		t.Errorf("manifest headers: %v", h)
	}
}
