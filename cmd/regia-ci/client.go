package main

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const maxPrintedBody = 2000

type risposta struct {
	Stato int
	Corpo []byte
}

// Dopo un timeout del proxy non sappiamo se il server abbia già salvato il deploy.
// Solo con un riferimento stabile il secondo invio aggiorna la stessa registrazione.
func retryResponse(status int, path string, body []byte) bool {
	switch status {
	case 502, 503, 504:
		return true
	case 522:
		var event struct {
			Reference string `json:"external_ref"`
		}
		return path == "/api/v1/devsecops/deployments" && json.Unmarshal(body, &event) == nil && event.Reference != ""
	}
	return false
}

// invia manda una richiesta a Regia. Restituisce (nil, nil) con --dry-run. Gli errori di rete e
// le risposte temporanee riconosciute da retryResponse si ritentano (tre tentativi in tutto); ogni altra risposta fuori da
// 2xx e da `accetta` si stampa e dà errore (uscita 2). Gli errori sono già stampati.
func (a *app) invia(percorso, tipo string, corpo []byte, gz bool, accepts ...int) (*risposta, error) {
	base := strings.TrimRight(a.g.url, "/")
	if a.g.dry {
		if base == "" {
			base = "<REGIA_URL>"
		}
		a.printSandbox("POST", base+percorso, corpo)
		return nil, nil
	}
	if base == "" {
		return nil, a.fallito("manca l'indirizzo di Regia: imposta REGIA_URL (o --url).")
	}
	if !strings.HasPrefix(base, "http://") && !strings.HasPrefix(base, "https://") {
		return nil, a.fallito("REGIA_URL deve cominciare con https:// (o http://): %q", base)
	}
	if a.token == "" {
		return nil, a.fallito("manca il token: imposta la variabile d'ambiente REGIA_TOKEN (non si passa da flag).")
	}
	invio := corpo
	if gz {
		var b bytes.Buffer
		w := gzip.NewWriter(&b)
		_, _ = w.Write(corpo)
		_ = w.Close()
		invio = b.Bytes()
	}
	var ultimo error
	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			attesa := time.Duration(0)
			if attempt-1 < len(a.attese) {
				attesa = a.attese[attempt-1]
			}
			time.Sleep(attesa)
		}
		req, err := http.NewRequest("POST", base+percorso, bytes.NewReader(invio))
		if err != nil {
			return nil, a.fallito("indirizzo non valido: %v", err)
		}
		req.Header.Set("Content-Type", tipo)
		req.Header.Set("Authorization", "Bearer "+a.token)
		req.Header.Set("User-Agent", "regia-ci/"+version)
		if gz {
			req.Header.Set("Content-Encoding", "gzip")
		}
		resp, err := a.http.Do(req)
		if err != nil {
			ultimo = fmt.Errorf("Regia non risponde: %s", a.maschera(err.Error()))
			continue
		}
		dati, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
		resp.Body.Close()
		r := &risposta{Stato: resp.StatusCode, Corpo: dati}
		if retryResponse(resp.StatusCode, percorso, corpo) {
			ultimo = fmt.Errorf("Regia ha risposto %d", resp.StatusCode)
			continue
		}
		if resp.StatusCode/100 == 2 {
			return r, nil
		}
		for _, s := range accepts {
			if s == resp.StatusCode {
				return r, nil
			}
		}
		return nil, a.httpError(r, percorso)
	}
	return nil, a.fallito("%v (dopo 3 tentativi)", ultimo)
}

func (a *app) fallito(formato string, v ...any) error {
	a.errore(formato, v...)
	return errExit
}

var errExit = fmt.Errorf("uscita 2")

// httpError stampa stato, code e detail del problem+json di Regia e, per 401 e 403, cosa fare.
func (a *app) httpError(r *risposta, percorso string) error {
	var p struct {
		Code   string `json:"code"`
		Detail string `json:"detail"`
		Title  string `json:"title"`
		Field  string `json:"field"`
	}
	_ = json.Unmarshal(r.Corpo, &p)
	riga := fmt.Sprintf("Regia ha risposto %d", r.Stato)
	if p.Code != "" {
		riga += " " + p.Code
	}
	if d := primo(p.Detail, p.Title); d != "" {
		riga += ": " + d
	} else if p.Code == "" {
		riga += ": " + troncato(strings.TrimSpace(string(r.Corpo)), 300)
	}
	if p.Field != "" {
		riga += " (campo " + p.Field + ")"
	}
	a.errore("%s", riga)
	if s := suggestion(r.Stato, percorso, p.Detail); s != "" {
		fmt.Fprintln(a.err, "  Suggerimento: "+s)
	}
	return errExit
}

func suggestion(stato int, percorso, detail string) string {
	switch stato {
	case 401:
		return "il token è sbagliato, scaduto o revocato: crea un token nuovo e aggiorna il segreto REGIA_TOKEN."
	case 403:
		switch {
		case strings.HasSuffix(percorso, "/gate"):
			return "il token ha solo devsecops.write: crealo con anche «Chiedere il gate di rilascio» (devsecops.gate)."
		case strings.Contains(percorso, "/testing/junit"):
			return "il token non ha devsecops.write né testing.execute: crealo dal membro con il ruolo «Pipeline»."
		}
		return "il token non ha «Inviare i dati delle pipeline» (devsecops.write): crealo dal membro con il ruolo «Pipeline»."
	case 422:
		if strings.HasSuffix(percorso, "/commits") {
			return "il servizio deve già esistere in Regia: manda prima un rilascio, un controllo o POST /services."
		}
		return "controlla il servizio e il codice dell'applicazione (devono esistere nel catalogo)."
	case 415:
		return "manca l'intestazione Content-Type corretta."
	}
	return ""
}

func (a *app) printSandbox(metodo, indirizzo string, corpo []byte) {
	fmt.Fprintf(a.out, "[dry-run] %s %s\n", metodo, indirizzo)
	fmt.Fprintf(a.out, "%s\n", troncato(string(corpo), maxPrintedBody))
}

func troncato(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + fmt.Sprintf("… (troncato, %d caratteri in tutto)", len(s))
}

// sendJSON serializza il corpo e lo manda; gz per i corpi grandi.
func (a *app) sendJSON(percorso string, corpo any, gz bool, accepts ...int) (*risposta, error) {
	b, err := json.Marshal(corpo)
	if err != nil {
		return nil, a.fallito("corpo non serializzabile: %v", err)
	}
	return a.invia(percorso, "application/json", b, gz, accepts...)
}

// riassunto stampa la riga col summary della risposta di Regia.
func (a *app) riassunto(r *risposta) {
	if r == nil {
		return
	}
	var d struct {
		Summary string `json:"summary"`
		Result  struct {
			Summary string `json:"summary"`
		} `json:"result"`
		Tests  int `json:"tests"`
		Passed int `json:"passed"`
		Failed int `json:"failed"`
		Cycle  struct {
			Name string `json:"name"`
		} `json:"cycle"`
	}
	_ = json.Unmarshal(r.Corpo, &d)
	switch {
	case d.Result.Summary != "":
		fmt.Fprintf(a.out, "Regia: %s\n", d.Result.Summary)
	case d.Summary != "":
		fmt.Fprintf(a.out, "Regia: %s\n", d.Summary)
	case d.Tests > 0:
		fmt.Fprintf(a.out, "Regia: %d test (%d superati, %d falliti) nel ciclo %s\n", d.Tests, d.Passed, d.Failed, d.Cycle.Name)
	default:
		fmt.Fprintf(a.out, "Regia: ricevuto (HTTP %d)\n", r.Stato)
	}
}

func pathEscape(s string) string { return url.PathEscape(s) }
