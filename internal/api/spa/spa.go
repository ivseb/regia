package spa

import (
	"io"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strconv"
	"strings"

	"regia/internal/api/shared"
)

// Spa serve il frontend compilato. I file con hash nel nome (assets/) si mettono in
// cache per un anno; index.html mai, così un aggiornamento è visibile subito.
// I percorsi che non sono file tornano index.html (routing lato client).
func (s *Server) Spa() http.Handler {
	files := http.FileServerFS(s.Web)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			shared.WriteProblem(w, r, http.StatusMethodNotAllowed, "route.method_not_allowed", "metodo non consentito")
			return
		}
		p := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if p != "" && p != "index.html" {
			if fi, err := fs.Stat(s.Web, p); err == nil && !fi.IsDir() {
				if strings.HasPrefix(p, "assets/") {
					w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
					if ext := path.Ext(p); ext == ".js" || ext == ".css" {
						w.Header().Add("Vary", "Accept-Encoding")
						if acceptsGzip(r.Header.Values("Accept-Encoding")) {
							if file, err := s.Web.Open(p + ".gz"); err == nil {
								defer file.Close()
								if stream, ok := file.(io.ReadSeeker); ok {
									w.Header().Set("Content-Encoding", "gzip")
									// Il nome originale conserva il MIME del modulo o del foglio di stile.
									http.ServeContent(w, r, p, fi.ModTime(), stream)
									return
								}
							}
						}
					}
				} else {
					// Manifesto e icone hanno un nome fisso: si ricontrollano, come index.html.
					w.Header().Set("Cache-Control", "no-cache")
					if path.Ext(p) == ".webmanifest" {
						// Le immagini minime non conoscono questo tipo e con nosniff il browser lo scarterebbe.
						w.Header().Set("Content-Type", "application/manifest+json")
					}
				}
				files.ServeHTTP(w, r)
				return
			}
		}
		index, err := fs.ReadFile(s.Web, "index.html")
		if err != nil {
			index = []byte(placeholder)
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		_, _ = w.Write(index)
	})
}

const placeholder = `<!doctype html><html lang="it"><meta charset="utf-8"><title>Regia</title>
<p>Il frontend non è incluso in questa build. Compilalo con <code>make web</code> e ricompila il binario.</p></html>`

// Un rifiuto esplicito (gzip;q=0) prevale sul carattere jolly.
func acceptsGzip(headers []string) bool {
	wildcard := false
	for _, line := range headers {
		for item := range strings.SplitSeq(line, ",") {
			name, params, err := mime.ParseMediaType(strings.TrimSpace(item))
			if err != nil {
				continue
			}
			allowed := true
			if q, ok := params["q"]; ok {
				weight, err := strconv.ParseFloat(q, 64)
				allowed = err == nil && weight > 0 && weight <= 1
			}
			switch name {
			case "gzip":
				return allowed
			case "*":
				wildcard = allowed
			}
		}
	}
	return wildcard
}
