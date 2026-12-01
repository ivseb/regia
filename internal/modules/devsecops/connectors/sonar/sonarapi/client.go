// Package sonarapi è un client minimo della Web API pubblica di SonarQube Server e di
// SonarQube Cloud (ex SonarCloud), scritto con la sola libreria standard. Legge soltanto: fa
// solo richieste GET.
//
// Autenticazione: un token utente (My Account → Security) nell'intestazione
// «Authorization: Bearer <token>», come chiedono SonarQube Cloud e SonarQube Server dalla 10.0.
// Se il server rifiuta il Bearer (401 sulla prima chiamata), il client riprova una volta con il
// token come utente di Basic, il modo delle versioni 9.x, e da lì continua così. Il token non
// compare mai negli errori.
//
// Chiamate (tutte documentate nella Web API pubblica):
//
//	GET api/authentication/validate                      il token è valido?
//	GET api/server/version                               versione (solo SonarQube Server)
//	GET api/components/search?qualifiers=TRK             progetti visibili (organization su Cloud)
//	GET api/project_branches/list?project=K              rami, ramo principale e ultima analisi
//	GET api/components/show?component=K                 ultima analisi (se i rami non si leggono)
//	GET api/qualitygates/project_status?projectKey=K     stato del quality gate e condizioni
//	GET api/measures/component?component=K&metricKeys=…  metriche principali
//
// 429 con Retry-After rispettato fino a MaxWait (SonarQube Cloud limita le richieste), 5xx
// ritentati due volte.
package sonarapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"regia/internal/modules/devsecops/connectors/github/ghapi"
)

// PageSize è il numero di progetti chiesti per pagina (il massimo della Web API).
const PageSize = 500

// TimeLayout è il formato delle date della Web API («2026-11-30T10:15:00+0100»).
const TimeLayout = "2006-01-02T15:04:05-0700"

// Metrics sono le metriche lette per ogni progetto.
var Metrics = []string{
	"bugs", "vulnerabilities", "security_hotspots", "code_smells", "coverage", "duplicated_lines_density",
	"reliability_rating", "security_rating", "sqale_rating", "security_review_rating", "ncloc",
}

// Options configura un client.
type Options struct {
	BaseURL string // già normalizzato (NormalizeBaseURL), senza / finale
	Token   string
	// Organization è la chiave dell'organizzazione su SonarQube Cloud ("" su SonarQube Server).
	Organization string
	HTTP         *http.Client
	MaxWait      time.Duration
	Sleep        func(context.Context, time.Duration) error
	Now          func() time.Time
}

// Client parla con un server Sonar. I contatori sono protetti; per il resto una
// sincronizzazione alla volta per integrazione.
type Client struct {
	o        Options
	mu       sync.Mutex
	basic    bool // il server ha rifiutato il Bearer: token come utente di Basic
	tried    bool // il ripiego su Basic è già stato provato
	requests int
	waited   float64
}

// Error è un errore dell'API, con un messaggio in italiano da mostrare.
type Error struct {
	Status      int
	Path        string
	Msg         string
	RateLimited bool
	Reset       time.Time
}

func (e *Error) Error() string { return e.Msg }

// IsRateLimited dice se l'errore è un limite di velocità non atteso.
func IsRateLimited(err error) (time.Time, bool) {
	var e *Error
	if errors.As(err, &e) && e.RateLimited {
		return e.Reset, true
	}
	return time.Time{}, false
}

// StatusOf restituisce lo stato HTTP di un errore dell'API (0 se non lo è).
func StatusOf(err error) int {
	var e *Error
	if errors.As(err, &e) {
		return e.Status
	}
	return 0
}

// New crea un client.
func New(o Options) (*Client, error) {
	if o.HTTP == nil {
		return nil, errors.New("client HTTP mancante")
	}
	if u, err := url.Parse(o.BaseURL); err != nil || o.BaseURL == "" || u.Host == "" {
		return nil, errors.New("URL di Sonar non valido")
	}
	if o.Token == "" {
		return nil, errors.New("manca il token")
	}
	if o.Sleep == nil {
		o.Sleep = func(ctx context.Context, d time.Duration) error {
			t := time.NewTimer(d)
			defer t.Stop()
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-t.C:
				return nil
			}
		}
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.MaxWait == 0 {
		o.MaxWait = 60 * time.Second
	}
	return &Client{o: o}, nil
}

// Requests è il numero di richieste fatte.
func (c *Client) Requests() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.requests
}

// Basic dice se il server accetta il token solo come utente di Basic (SonarQube 9.x).
func (c *Client) Basic() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.basic
}

// IsCloud dice se l'indirizzo è di SonarQube Cloud (sonarcloud.io, sonarqube.us).
func IsCloud(base string) bool {
	u, err := url.Parse(base)
	if err != nil {
		return false
	}
	h := strings.ToLower(u.Hostname())
	for _, d := range []string{"sonarcloud.io", "sonarqube.us"} {
		if h == d || strings.HasSuffix(h, "."+d) {
			return true
		}
	}
	return false
}

// NormalizeBaseURL valida l'indirizzo del server e lo porta alla radice dell'interfaccia
// (senza «/api» né / finale): https://sonar.azienda.it, https://sonar.azienda.it/sonar,
// https://sonarcloud.io.
func NormalizeBaseURL(raw string, p ghapi.Policy) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", errors.New("serve l'indirizzo di Sonar (per esempio https://sonar.azienda.it o https://sonarcloud.io)")
	}
	if len(raw) > 300 {
		return "", errors.New("URL troppo lungo")
	}
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.Opaque != "" {
		return "", errors.New("URL non valido")
	}
	switch u.Scheme {
	case "https":
	case "http":
		if p != ghapi.Any && p != ghapi.Private {
			return "", errors.New("serve https: il token viaggerebbe in chiaro")
		}
	default:
		return "", errors.New("sono ammessi solo URL https")
	}
	if u.User != nil {
		return "", errors.New("niente credenziali nell'URL: il token si configura a parte")
	}
	if u.RawQuery != "" || u.Fragment != "" {
		return "", errors.New("l'URL non deve avere parametri né frammenti")
	}
	host := strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
	switch p {
	case ghapi.Public:
		if ip, err := netip.ParseAddr(host); err == nil {
			if !p.Allowed(ip) {
				return "", fmt.Errorf("%w: indirizzo interno. Per un SonarQube nella rete interna attiva «Rete interna»", ghapi.ErrBlocked)
			}
		} else if localName(host) {
			return "", fmt.Errorf("%w: nome di rete locale. Per un SonarQube nella rete interna attiva «Rete interna»", ghapi.ErrBlocked)
		}
	case ghapi.Private:
		if ip, err := netip.ParseAddr(host); err == nil && !p.Allowed(ip) {
			return "", fmt.Errorf("%w: indirizzo link-local o riservato", ghapi.ErrBlocked)
		}
	}
	path := strings.TrimRight(u.Path, "/")
	path = strings.TrimSuffix(path, "/api")
	path = strings.TrimRight(path, "/")
	return u.Scheme + "://" + u.Host + path, nil
}

func localName(host string) bool {
	return host == "localhost" || !strings.Contains(host, ".") ||
		strings.HasSuffix(host, ".localhost") || strings.HasSuffix(host, ".local") ||
		strings.HasSuffix(host, ".internal") || strings.HasSuffix(host, ".lan") || strings.HasSuffix(host, ".home.arpa")
}

// ---------------------------------------------------------------------
// Chiamate
// ---------------------------------------------------------------------

// Validate dice se il server accetta il token.
func (c *Client) Validate(ctx context.Context) error {
	var out struct {
		Valid bool `json:"valid"`
	}
	if err := c.get(ctx, "/api/authentication/validate", nil, &out); err != nil {
		return err
	}
	if !out.Valid {
		return &Error{Status: http.StatusUnauthorized, Path: "/api/authentication/validate",
			Msg: "Sonar non riconosce il token: controlla che sia un token utente valido e non scaduto"}
	}
	return nil
}

// Version restituisce la versione del server ("" se non si legge, per esempio su Cloud).
func (c *Client) Version(ctx context.Context) string {
	var raw []byte // testo semplice, non JSON
	if err := c.get(ctx, "/api/server/version", nil, &raw); err != nil {
		return ""
	}
	return truncate(strings.TrimSpace(string(raw)), 40)
}

// Project è un progetto visibile al token.
type Project struct {
	Key  string `json:"key"`
	Name string `json:"name"`
}

// Projects elenca i progetti visibili (al massimo max).
func (c *Client) Projects(ctx context.Context, max int) ([]Project, int, error) {
	out := []Project{}
	total := 0
	for page := 1; ; page++ {
		q := url.Values{"qualifiers": {"TRK"}, "ps": {strconv.Itoa(PageSize)}, "p": {strconv.Itoa(page)}}
		if c.o.Organization != "" {
			q.Set("organization", c.o.Organization)
		}
		var r struct {
			Paging struct {
				PageIndex int `json:"pageIndex"`
				PageSize  int `json:"pageSize"`
				Total     int `json:"total"`
			} `json:"paging"`
			Components []Project `json:"components"`
		}
		if err := c.get(ctx, "/api/components/search", q, &r); err != nil {
			return nil, 0, err
		}
		total = r.Paging.Total
		for _, p := range r.Components {
			if p.Key != "" && len(out) < max {
				if p.Name == "" {
					p.Name = p.Key
				}
				out = append(out, p)
			}
		}
		if len(r.Components) == 0 || page*PageSize >= total || len(out) >= max {
			return out, total, nil
		}
	}
}

// Branch è un ramo di un progetto.
type Branch struct {
	Name     string     `json:"name"`
	Main     bool       `json:"isMain"`
	Type     string     `json:"type"`
	Analysis *time.Time `json:"-"`
	Gate     string     `json:"-"`
}

// Branches elenca i rami di un progetto (su SonarQube Community Edition c'è solo il principale).
func (c *Client) Branches(ctx context.Context, project string) ([]Branch, error) {
	var r struct {
		Branches []struct {
			Name   string `json:"name"`
			IsMain bool   `json:"isMain"`
			Type   string `json:"type"`
			Status struct {
				QualityGateStatus string `json:"qualityGateStatus"`
			} `json:"status"`
			AnalysisDate string `json:"analysisDate"`
		} `json:"branches"`
	}
	if err := c.get(ctx, "/api/project_branches/list", url.Values{"project": {project}}, &r); err != nil {
		return nil, err
	}
	out := make([]Branch, 0, len(r.Branches))
	for _, b := range r.Branches {
		out = append(out, Branch{Name: b.Name, Main: b.IsMain, Type: b.Type, Analysis: ParseTime(b.AnalysisDate), Gate: b.Status.QualityGateStatus})
	}
	return out, nil
}

// LastAnalysis legge la data dell'ultima analisi del progetto (ramo principale).
func (c *Client) LastAnalysis(ctx context.Context, project string) (*time.Time, error) {
	var r struct {
		Component struct {
			AnalysisDate string `json:"analysisDate"`
		} `json:"component"`
	}
	if err := c.get(ctx, "/api/components/show", url.Values{"component": {project}}, &r); err != nil {
		return nil, err
	}
	return ParseTime(r.Component.AnalysisDate), nil
}

// Condition è una condizione del quality gate.
type Condition struct {
	Metric     string `json:"metric"`
	Status     string `json:"status"` // OK | WARN | ERROR | NONE
	Comparator string `json:"comparator,omitempty"`
	Threshold  string `json:"threshold,omitempty"`
	Actual     string `json:"actual,omitempty"`
}

// GateStatus è lo stato del quality gate di un progetto.
type GateStatus struct {
	Status     string      `json:"status"` // OK | WARN | ERROR | NONE
	Conditions []Condition `json:"conditions"`
}

// QualityGate legge lo stato del quality gate ("" = ramo principale).
func (c *Client) QualityGate(ctx context.Context, project, branch string) (*GateStatus, error) {
	q := url.Values{"projectKey": {project}}
	if branch != "" {
		q.Set("branch", branch)
	}
	var r struct {
		ProjectStatus struct {
			Status     string `json:"status"`
			Conditions []struct {
				Status         string `json:"status"`
				MetricKey      string `json:"metricKey"`
				Comparator     string `json:"comparator"`
				ErrorThreshold string `json:"errorThreshold"`
				ActualValue    string `json:"actualValue"`
			} `json:"conditions"`
		} `json:"projectStatus"`
	}
	if err := c.get(ctx, "/api/qualitygates/project_status", q, &r); err != nil {
		return nil, err
	}
	out := &GateStatus{Status: strings.ToUpper(r.ProjectStatus.Status), Conditions: []Condition{}}
	if out.Status == "" {
		out.Status = "NONE"
	}
	for _, x := range r.ProjectStatus.Conditions {
		out.Conditions = append(out.Conditions, Condition{Metric: x.MetricKey, Status: strings.ToUpper(x.Status),
			Comparator: x.Comparator, Threshold: x.ErrorThreshold, Actual: x.ActualValue})
	}
	return out, nil
}

// Measures legge le metriche principali (Metrics) come testo, per chiave.
func (c *Client) Measures(ctx context.Context, project, branch string) (map[string]string, error) {
	q := url.Values{"component": {project}, "metricKeys": {strings.Join(Metrics, ",")}}
	if branch != "" {
		q.Set("branch", branch)
	}
	var r struct {
		Component struct {
			Measures []struct {
				Metric string `json:"metric"`
				Value  string `json:"value"`
			} `json:"measures"`
		} `json:"component"`
	}
	if err := c.get(ctx, "/api/measures/component", q, &r); err != nil {
		return nil, err
	}
	out := map[string]string{}
	for _, m := range r.Component.Measures {
		if m.Value != "" {
			out[m.Metric] = m.Value
		}
	}
	return out, nil
}

// DashboardURL è il link alla pagina del progetto nell'interfaccia di Sonar.
func DashboardURL(base, project, branch string) string {
	q := url.Values{"id": {project}}
	if branch != "" {
		q.Set("branch", branch)
	}
	return base + "/dashboard?" + q.Encode()
}

// ParseTime legge una data della Web API (nil se vuota o illeggibile).
func ParseTime(s string) *time.Time {
	if s == "" {
		return nil
	}
	for _, layout := range []string{TimeLayout, time.RFC3339} {
		if t, err := time.Parse(layout, s); err == nil {
			return &t
		}
	}
	return nil
}

// Rating traduce un rating numerico («1.0» … «5.0») nella lettera (A … E); "" se non c'è.
func Rating(v string) string {
	f, err := strconv.ParseFloat(v, 64)
	if err != nil || f < 1 || f > 5 {
		return ""
	}
	return string(rune('A' + int(f+0.5) - 1))
}

// ---------------------------------------------------------------------
// Trasporto
// ---------------------------------------------------------------------

func (c *Client) get(ctx context.Context, path string, q url.Values, dst any) error {
	full := c.o.BaseURL + path
	if len(q) > 0 {
		full += "?" + q.Encode()
	}
	for attempt := 0; ; attempt++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, full, nil)
		if err != nil {
			return err
		}
		req.Header.Set("Accept", "application/json")
		req.Header.Set("User-Agent", "regia-connector")
		c.mu.Lock()
		basic := c.basic
		c.requests++
		c.mu.Unlock()
		if basic {
			req.SetBasicAuth(c.o.Token, "")
		} else {
			req.Header.Set("Authorization", "Bearer "+c.o.Token)
		}
		resp, err := c.o.HTTP.Do(req)
		if err != nil {
			return networkError(err)
		}
		if resp.StatusCode >= 200 && resp.StatusCode < 300 {
			defer resp.Body.Close()
			if b, ok := dst.(*[]byte); ok {
				*b, err = io.ReadAll(io.LimitReader(resp.Body, 64<<10))
				return err
			}
			if err := json.NewDecoder(io.LimitReader(resp.Body, 32<<20)).Decode(dst); err != nil {
				return fmt.Errorf("risposta di Sonar non leggibile (%s): %v. Se è una pagina HTML, davanti a Sonar c'è un accesso SSO o un proxy che risponde al posto suo", path, err)
			}
			return nil
		}
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
		resp.Body.Close()
		if resp.StatusCode == http.StatusUnauthorized {
			c.mu.Lock()
			retry := !c.tried && !c.basic
			c.tried = true
			if retry {
				c.basic = true // SonarQube 9.x: il token come utente di Basic
			}
			c.mu.Unlock()
			if retry {
				continue
			}
			c.mu.Lock()
			c.basic = false
			c.mu.Unlock()
		}
		if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode == http.StatusServiceUnavailable && resp.Header.Get("Retry-After") != "" {
			wait := time.Minute
			if s, err := strconv.Atoi(resp.Header.Get("Retry-After")); err == nil && s >= 0 {
				wait = time.Duration(s) * time.Second
			}
			if wait <= c.o.MaxWait && attempt < 3 {
				c.mu.Lock()
				c.waited += wait.Seconds()
				c.mu.Unlock()
				if err := c.o.Sleep(ctx, wait); err != nil {
					return err
				}
				continue
			}
			reset := c.o.Now().Add(wait)
			return &Error{Status: resp.StatusCode, Path: path, RateLimited: true, Reset: reset,
				Msg: fmt.Sprintf("Sonar chiede di rallentare (%d): si riprende dopo le %s", resp.StatusCode, reset.Local().Format("15:04"))}
		}
		if resp.StatusCode >= 500 && attempt < 2 {
			if err := c.o.Sleep(ctx, time.Duration(attempt+1)*time.Second); err != nil {
				return err
			}
			continue
		}
		return apiError(resp.StatusCode, path, q, raw)
	}
}

// detailOf estrae il messaggio di un errore di Sonar ({"errors":[{"msg":"…"}]}).
func detailOf(body []byte) string {
	var j struct {
		Errors []struct {
			Msg string `json:"msg"`
		} `json:"errors"`
	}
	if json.Unmarshal(body, &j) == nil && len(j.Errors) > 0 && j.Errors[0].Msg != "" {
		return ": " + truncate(strings.TrimSpace(j.Errors[0].Msg), 240)
	}
	return ""
}

func apiError(status int, path string, q url.Values, body []byte) error {
	detail := detailOf(body)
	what := path
	if k := q.Get("projectKey") + q.Get("component") + q.Get("project"); k != "" {
		what = k
	}
	var msg string
	switch status {
	case http.StatusUnauthorized:
		msg = "Sonar non ha accettato il token (401): controlla che sia un token utente valido e non scaduto" + detail
	case http.StatusForbidden:
		msg = "Sonar ha negato la lettura di «" + what + "» (403): al token manca il permesso «Browse» sul progetto" + detail
	case http.StatusNotFound:
		msg = "non trovato su Sonar (404): «" + what + "». Controlla la chiave del progetto, il ramo o l'organizzazione" + detail
	case http.StatusBadRequest:
		msg = "Sonar ha rifiutato la richiesta su «" + what + "» (400)" + detail
	default:
		msg = fmt.Sprintf("Sonar ha risposto %d su %s%s", status, what, detail)
	}
	return &Error{Status: status, Path: path, Msg: msg}
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}

func networkError(err error) error {
	if errors.Is(err, ghapi.ErrBlocked) {
		return fmt.Errorf("%w. Se SonarQube è nella rete interna, attiva «Rete interna» nell'integrazione", err)
	}
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		return err
	}
	msg := err.Error() // l'URL senza intestazioni: il token non compare
	switch {
	case strings.Contains(msg, "x509:") || strings.Contains(msg, "certificate"):
		return fmt.Errorf("certificato TLS non valido: aggiungi la CA interna nell'integrazione (%v)", err)
	case strings.Contains(msg, "no such host"):
		return fmt.Errorf("nome host non risolto: controlla l'indirizzo, o attiva il proxy se la rete aziendale lo richiede (%v)", err)
	case strings.Contains(msg, "connection refused"):
		return fmt.Errorf("connessione rifiutata: il server non risponde su quella porta (%v)", err)
	case strings.Contains(msg, "timeout"):
		return fmt.Errorf("Sonar non ha risposto in tempo: se la rete aziendale esce solo dal proxy, attiva «Usa il proxy» (%v)", err)
	}
	return fmt.Errorf("errore di rete verso Sonar: %v", err)
}
