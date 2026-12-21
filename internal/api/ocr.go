package api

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
	"regia/internal/platform/auth"
)

// OCR is an optional, operator-managed reader. The caller never supplies
// a URL or credentials. Only the matching tenant sees the extra formats.
type OCR struct {
	tenant, endpoint string
	client           *http.Client
	slots            chan struct{}
}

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

func (o *OCR) allowed(p *auth.Principal) bool {
	return o != nil && p.TenantID == o.tenant && p.MemberID != "" && p.TokenID == "" &&
		(p.Can("portal.submit") || p.Can("element.write") || p.Can("element.read") && p.Can("projects.plan"))
}

const maxOCRBytes = 16 << 20

var ocrID = regexp.MustCompile("^[0-9a-f]{32}$")

func (s *Server) aiOCR(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	quiet(r)
	w.Header().Set("Cache-Control", "no-store")
	if !s.ocr.allowed(p) || p.TenantID != r.PathValue("tenant") {
		s.aiError(w, r, ai.ErrForbidden)
		return
	}
	off, err := s.modulesOff(r.Context(), p.TenantID)
	if err != nil {
		s.aiError(w, r, err)
		return
	}
	demand := !off["demand"] && (p.Can("portal.submit") || p.Can("element.write"))
	projects := !off["projects"] && p.Can("element.read") && (p.Can("projects.plan") || p.Can("element.write"))
	if !demand && !projects {
		s.aiError(w, r, ai.ErrForbidden)
		return
	}
	s.ocr.forward(w, r, p)
}

// The service sees only an opaque owner and the bytes. Never forward a
// filename, a browser cookie, or the user's Regia session to the reader.
func (o *OCR) forward(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	endpoint := o.endpoint + "/jobs"
	var body io.Reader
	if r.Method == http.MethodPost {
		if r.ContentLength > maxOCRBytes {
			writeProblem(w, r, http.StatusRequestEntityTooLarge, "ocr.failed", "")
			return
		}
		select {
		case o.slots <- struct{}{}:
			defer func() { <-o.slots }()
		default:
			writeProblem(w, r, http.StatusTooManyRequests, "ocr.failed", "")
			return
		}
		b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxOCRBytes))
		if err != nil {
			writeProblem(w, r, http.StatusRequestEntityTooLarge, "ocr.failed", "")
			return
		}
		switch http.DetectContentType(b) {
		case "application/pdf", "image/png", "image/jpeg":
		default:
			writeProblem(w, r, http.StatusUnsupportedMediaType, "ocr.failed", "")
			return
		}
		body = bytes.NewReader(b)
	} else {
		id := r.PathValue("id")
		if !ocrID.MatchString(id) {
			writeProblem(w, r, http.StatusNotFound, "ocr.failed", "")
			return
		}
		endpoint += "/" + id
	}
	req, err := http.NewRequestWithContext(r.Context(), r.Method, endpoint, body)
	if err != nil {
		writeProblem(w, r, http.StatusServiceUnavailable, "ocr.failed", "")
		return
	}
	owner := sha256.Sum256([]byte(p.TenantID + "/" + p.MemberID + "/" + p.AccountID))
	req.Header.Set("X-Owner", fmt.Sprintf("%x", owner))
	if body != nil {
		req.Header.Set("Content-Type", "application/octet-stream")
	}
	res, err := o.client.Do(req)
	if err != nil {
		writeProblem(w, r, http.StatusServiceUnavailable, "ocr.failed", "")
		return
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case 204:
		w.WriteHeader(http.StatusNoContent)
	case 404, 413, 415, 422, 429:
		writeProblem(w, r, res.StatusCode, "ocr.failed", "")
	case 200, 202:
		b, err := io.ReadAll(io.LimitReader(res.Body, 4<<20))
		if err != nil || !json.Valid(b) {
			writeProblem(w, r, http.StatusBadGateway, "ocr.failed", "")
			return
		}
		writeJSON(w, res.StatusCode, json.RawMessage(b))
	default:
		writeProblem(w, r, http.StatusServiceUnavailable, "ocr.failed", "")
	}
}
