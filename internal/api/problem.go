package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"regia/internal/platform/db"
)

// Problem è il formato di errore RFC 9457 (application/problem+json).
type Problem struct {
	Type   string `json:"type"`
	Title  string `json:"title"`
	Status int    `json:"status"`
	Detail string `json:"detail,omitempty"`
	// Code è un identificativo stabile per il client (es. "auth.invalid_credentials").
	Code  string `json:"code"`
	Field string `json:"field,omitempty"`
	// Estensioni per validazione, query, conferme e blocchi di modifica.
	Problems any  `json:"problems,omitempty"`
	Pos      *int `json:"pos,omitempty"`
	End      *int `json:"end,omitempty"`
	Effects  any  `json:"effects,omitempty"`
	Lock     any  `json:"lock,omitempty"`
	// Params sono i valori variabili del messaggio (es. {"perm": "tenant.admin"}): il client
	// li inserisce nella traduzione del code. Il detail italiano resta come riserva.
	Params    map[string]any `json:"params,omitempty"`
	RequestID string         `json:"request_id,omitempty"`
}

func writeProblem(w http.ResponseWriter, r *http.Request, status int, code, detail string) {
	writeProblemParams(w, r, status, code, detail, nil)
}

// writeProblemParams è writeProblem con i parametri del messaggio, per la traduzione nel client.
func writeProblemParams(w http.ResponseWriter, r *http.Request, status int, code, detail string, params map[string]any) {
	problemFieldParams(w, r, status, code, detail, "", params)
}

func problemField(w http.ResponseWriter, r *http.Request, status int, code, detail, field string) {
	problemFieldParams(w, r, status, code, detail, field, nil)
}

func problemFieldParams(w http.ResponseWriter, r *http.Request, status int, code, detail, field string, params map[string]any) {
	writeProblemDetails(w, r, Problem{Status: status, Code: code, Detail: detail, Field: field, Params: params})
}

func completeProblem(r *http.Request, p Problem) Problem {
	// Anche una validazione con dettagli deve segnalare l'attesa scaduta nel pool.
	if db.AcquireTimedOut(r.Context()) && p.Status != http.StatusServiceUnavailable {
		p = Problem{Status: http.StatusServiceUnavailable, Code: "internal.unavailable"}
	}
	p.Type = "about:blank"
	p.Title = http.StatusText(p.Status)
	p.RequestID = requestID(r.Context())
	return p
}

func writeProblemDetails(w http.ResponseWriter, r *http.Request, p Problem) {
	p = completeProblem(r, p)
	writeProblemBody(w, p.Status, p)
}

func writeProblemBody(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeWebhookResult(w http.ResponseWriter, r *http.Request, status int, message string, result any) {
	if status >= 400 {
		writeProblem(w, r, status, "webhook.failed", message)
		return
	}
	writeJSON(w, status, result)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	// Gli stati dinamici non possono inviare contenuti di successo come errori.
	if status >= 400 {
		writeProblemBody(w, status, Problem{Type: "about:blank", Title: http.StatusText(status), Status: status, Code: "internal"})
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

const maxJSONBody = 1 << 20 // 1 MiB: i file passano dagli allegati, non dal JSON

// decodeJSON legge un corpo JSON rifiutando campi sconosciuti e corpi troppo grandi.
func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	return decodeJSONLimit(w, r, dst, maxJSONBody)
}

func decodeJSONLimit(w http.ResponseWriter, r *http.Request, dst any, limit int64) bool {
	if ct := r.Header.Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		writeProblem(w, r, http.StatusUnsupportedMediaType, "request.content_type", "serve Content-Type: application/json")
		return false
	}
	if err := decodeBody(r, http.MaxBytesReader(w, r.Body, limit), dst); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			writeProblem(w, r, http.StatusRequestEntityTooLarge, "request.too_large", "corpo della richiesta troppo grande")
		} else {
			writeProblem(w, r, http.StatusBadRequest, "request.invalid_json", fmt.Sprintf("JSON non valido: %v", err))
		}
		return false
	}
	return true
}
