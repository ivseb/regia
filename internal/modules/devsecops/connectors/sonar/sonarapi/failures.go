package sonarapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"regia/internal/modules/devsecops/connectors/github/ghapi"
	"regia/internal/platform/clip"
)

// failureStep decide che cosa fare di una risposta non riuscita (il corpo è già letto e chiuso):
// retry è vero se la richiesta va rifatta, altrimenti err è l'esito definitivo.
func (c *Client) failureStep(ctx context.Context, resp *http.Response, path string, attempt int, raw []byte, q url.Values) (retry bool, err error) {
	if resp.StatusCode == http.StatusUnauthorized && c.retryAsBasic() {
		return true, nil
	}
	if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode == http.StatusServiceUnavailable && resp.Header.Get("Retry-After") != "" {
		return c.rateLimitStep(ctx, resp, path, attempt)
	}
	if resp.StatusCode >= 500 && attempt < 2 {
		if err := c.o.Sleep(ctx, time.Duration(attempt+1)*time.Second); err != nil {
			return false, err
		}
		return true, nil
	}
	return false, apiError(resp.StatusCode, path, q, raw)
}

// rateLimitStep attende e riprova se l'attesa è accettabile, altrimenti restituisce l'errore con l'ora di ripresa.
func (c *Client) rateLimitStep(ctx context.Context, resp *http.Response, path string, attempt int) (bool, error) {
	wait := time.Minute
	if s, err := strconv.Atoi(resp.Header.Get("Retry-After")); err == nil && s >= 0 {
		wait = time.Duration(s) * time.Second
	}
	if wait <= c.o.MaxWait && attempt < 3 {
		c.mu.Lock()
		c.waited += wait.Seconds()
		c.mu.Unlock()
		if err := c.o.Sleep(ctx, wait); err != nil {
			return false, err
		}
		return true, nil
	}
	reset := c.o.Now().Add(wait)
	return false, &Error{Status: resp.StatusCode, Path: path, RateLimited: true, Reset: reset,
		Msg: fmt.Sprintf("Sonar chiede di rallentare (%d): si riprende dopo le %s", resp.StatusCode, reset.Local().Format("15:04"))}
}

// detailOf estrae il messaggio di un errore di Sonar ({"errors":[{"msg":"…"}]}).
func detailOf(body []byte) string {
	var j struct {
		Errors []struct {
			Msg string `json:"msg"`
		} `json:"errors"`
	}
	if json.Unmarshal(body, &j) == nil && len(j.Errors) > 0 && j.Errors[0].Msg != "" {
		return ": " + clip.Runes(strings.TrimSpace(j.Errors[0].Msg), 240)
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

// retryAsBasic gestisce il 401: la prima volta passa al token come utente di Basic (SonarQube 9.x)
// e chiede di riprovare; altrimenti rimette Bearer e restituisce falso.
func (c *Client) retryAsBasic() bool {
	c.mu.Lock()
	retry := !c.tried && !c.basic
	c.tried = true
	if retry {
		c.basic = true // SonarQube 9.x: il token come utente di Basic
	}
	c.mu.Unlock()
	if retry {
		return true
	}
	c.mu.Lock()
	c.basic = false
	c.mu.Unlock()
	return false
}
