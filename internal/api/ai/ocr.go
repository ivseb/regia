package ai

import (
	"bytes"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"time"

	"regia/internal/ai"
	"regia/internal/api/shared"
	"regia/internal/platform/auth"
)

// OCR usa esclusivamente il servizio configurato dal gestore per l’organizzazione abilitata.
type OCR struct {
	tenant, endpoint string
	client           *http.Client
	slots            chan struct{}
}

// NewOCR accetta un servizio configurato dal gestore e verifica il certificato tramite le autorità locali.
func NewOCR(endpoint, tenant, dir string) (*OCR, error) {
	if endpoint == "" && tenant == "" && dir == "" {
		return nil, nil
	}
	u, err := url.Parse(endpoint)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" || tenant == "" || dir == "" {
		return nil, fmt.Errorf("invalid OCR configuration")
	}
	pem, err := os.ReadFile(filepath.Join(dir, "server.crt"))
	if err != nil {
		return nil, err
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(pem) {
		return nil, fmt.Errorf("invalid OCR certificate")
	}
	pair, err := tls.LoadX509KeyPair(filepath.Join(dir, "client.crt"), filepath.Join(dir, "client.key"))
	if err != nil {
		return nil, err
	}
	client := &http.Client{
		Timeout:       30 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		Transport: &http.Transport{IdleConnTimeout: 60 * time.Second, MaxConnsPerHost: 12, TLSHandshakeTimeout: 5 * time.Second,
			TLSClientConfig: &tls.Config{RootCAs: roots, Certificates: []tls.Certificate{pair}, MinVersion: tls.VersionTLS13}},
	}
	return &OCR{tenant, endpoint, client, make(chan struct{}, 2)}, nil
}

// Allowed riserva l’OCR ai membri autorizzati dell’organizzazione configurata ed esclude le richieste con token personale.
func (o *OCR) Allowed(p *auth.Principal) bool {
	return o != nil && p.TenantID == o.tenant && p.MemberID != "" && p.TokenID == "" &&
		(p.Can("portal.submit") || p.Can("element.write") || p.Can("element.read") && p.Can("projects.plan"))
}

// Il proxy inoltra il JSON del lettore senza ricodificarlo. Questi tipi descrivono
// solo i campi pubblici dei lavori definiti in deploy/ocr/service.py e reader.py.
type ocrAccepted struct {
	ID string `json:"id"`
}

// ocrStatus contiene le pagine a lettura conclusa e il motivo solo in caso di errore.
type ocrStatus struct {
	State  string    `json:"state"`
	Total  int       `json:"total"`
	Done   int       `json:"done"`
	Pages  []ocrPage `json:"pages,omitempty"`
	Reason string    `json:"reason,omitempty"`
}

// ocrPage ha un punteggio solo per il testo riconosciuto da un’immagine. Anche zero è un punteggio valido.
type ocrPage struct {
	Text   string `json:"text"`
	OCR    bool   `json:"ocr"`
	Tables int    `json:"tables"`
	Check  bool   `json:"check"`
	Score  *int   `json:"score,omitempty"`
}

const maxOCRBytes = 16 << 20

var ocrID = regexp.MustCompile("^[0-9a-f]{32}$")

// aiOCR inoltra al lettore OCR dell'organizzazione un documento (PDF, PNG o JPEG, fino a 16 MiB), ne legge l'esito o lo elimina.
// Solo per i membri autorizzati dell'organizzazione configurata, non con token personale.
func (s *Server) aiOCR(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.Quiet(r)
	w.Header().Set("Cache-Control", "no-store")
	if s.OCR == nil || !s.OCR.Allowed(p) || p.TenantID != r.PathValue("tenant") {
		s.AiError(w, r, ai.ErrForbidden)
		return
	}
	off, err := s.ModulesOff(r.Context(), p.TenantID)
	if err != nil {
		s.AiError(w, r, err)
		return
	}
	demand := !off["demand"] && (p.Can("portal.submit") || p.Can("element.write"))
	projects := !off["projects"] && p.Can("element.read") && (p.Can("projects.plan") || p.Can("element.write"))
	if !demand && !projects {
		s.AiError(w, r, ai.ErrForbidden)
		return
	}
	s.OCR.Forward(w, r, p)
}

// Forward invia al lettore solo il contenuto e un identificativo opaco del proprietario.
// Nome del file, cookie e sessione restano nel server di Regia.
func (o *OCR) Forward(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	endpoint := o.endpoint + "/jobs"
	var body io.Reader
	if r.Method == http.MethodPost {
		if r.ContentLength > maxOCRBytes {
			shared.WriteProblem(w, r, http.StatusRequestEntityTooLarge, "ocr.failed", "")
			return
		}
		select {
		case o.slots <- struct{}{}:
			defer func() { <-o.slots }()
		default:
			shared.WriteProblem(w, r, http.StatusTooManyRequests, "ocr.failed", "")
			return
		}
		b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxOCRBytes))
		if err != nil {
			shared.WriteProblem(w, r, http.StatusRequestEntityTooLarge, "ocr.failed", "")
			return
		}
		switch http.DetectContentType(b) {
		case "application/pdf", "image/png", "image/jpeg":
		default:
			shared.WriteProblem(w, r, http.StatusUnsupportedMediaType, "ocr.failed", "")
			return
		}
		body = bytes.NewReader(b)
	} else {
		id := r.PathValue("id")
		if !ocrID.MatchString(id) {
			shared.WriteProblem(w, r, http.StatusNotFound, "ocr.failed", "")
			return
		}
		endpoint += "/" + id
	}
	req, err := http.NewRequestWithContext(r.Context(), r.Method, endpoint, body)
	if err != nil {
		shared.WriteProblem(w, r, http.StatusServiceUnavailable, "ocr.failed", "")
		return
	}
	owner := sha256.Sum256([]byte(p.TenantID + "/" + p.MemberID + "/" + p.AccountID))
	req.Header.Set("X-Owner", fmt.Sprintf("%x", owner))
	if body != nil {
		req.Header.Set("Content-Type", "application/octet-stream")
	}
	res, err := o.client.Do(req)
	if err != nil {
		shared.WriteProblem(w, r, http.StatusServiceUnavailable, "ocr.failed", "")
		return
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case 204:
		w.WriteHeader(http.StatusNoContent)
	case 404, 413, 415, 422, 429:
		shared.WriteProblem(w, r, res.StatusCode, "ocr.failed", "")
	case 200, 202:
		b, err := io.ReadAll(io.LimitReader(res.Body, 4<<20))
		if err != nil || !json.Valid(b) {
			shared.WriteProblem(w, r, http.StatusBadGateway, "ocr.failed", "")
			return
		}
		shared.WriteJSON(w, res.StatusCode, json.RawMessage(b))
	default:
		shared.WriteProblem(w, r, http.StatusServiceUnavailable, "ocr.failed", "")
	}
}
