package shared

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

// WriteProblem restituisce un errore con il codice per la traduzione e un messaggio di riserva.
func WriteProblem(w http.ResponseWriter, r *http.Request, status int, code, detail string) {
	WriteProblemParams(w, r, status, code, detail, nil)
}

// WriteProblemParams è writeProblem con i parametri del messaggio, per la traduzione nel client.
func WriteProblemParams(w http.ResponseWriter, r *http.Request, status int, code, detail string, params map[string]any) {
	problemFieldParams(w, r, status, code, detail, "", params)
}

// ProblemField associa l’errore al campo che il client deve segnalare all’utente.
func ProblemField(w http.ResponseWriter, r *http.Request, status int, code, detail, field string) {
	problemFieldParams(w, r, status, code, detail, field, nil)
}

func problemFieldParams(w http.ResponseWriter, r *http.Request, status int, code, detail, field string, params map[string]any) {
	WriteProblemDetails(w, r, Problem{Status: status, Code: code, Detail: detail, Field: field, Params: params})
}

// CompleteProblem aggiunge i dati della richiesta e dà precedenza allo stato 503 se è scaduta l’attesa di una connessione.
func CompleteProblem(r *http.Request, p Problem) Problem {
	// Anche una validazione con dettagli deve segnalare l'attesa scaduta nel pool.
	if db.AcquireTimedOut(r.Context()) && p.Status != http.StatusServiceUnavailable {
		p = Problem{Status: http.StatusServiceUnavailable, Code: "internal.unavailable"}
	}
	p.Type = "about:blank"
	p.Title = http.StatusText(p.Status)
	p.RequestID = RequestID(r.Context())
	return p
}

// WriteProblemDetails completa l’errore strutturato prima di usare lo stesso stato HTTP nella risposta e nel corpo.
func WriteProblemDetails(w http.ResponseWriter, r *http.Request, p Problem) {
	p = CompleteProblem(r, p)
	WriteProblemBody(w, p.Status, p)
}

// WriteProblemBody invia il corpo già preparato con il tipo di contenuto application/problem+json.
func WriteProblemBody(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// WriteWebhookResult restituisce l’esito del webhook e converte gli stati di errore nel formato comune con codice webhook.failed.
func WriteWebhookResult(w http.ResponseWriter, r *http.Request, status int, message string, result any) {
	if status >= 400 {
		WriteProblem(w, r, status, "webhook.failed", message)
		return
	}
	WriteJSON(w, status, result)
}

// WriteJSON invia il risultato in JSON e lo sostituisce con un errore generico se lo stato HTTP indica un fallimento.
func WriteJSON(w http.ResponseWriter, status int, v any) {
	// Gli stati dinamici non possono inviare contenuti di successo come errori.
	if status >= 400 {
		WriteProblemBody(w, status, Problem{Type: "about:blank", Title: http.StatusText(status), Status: status, Code: "internal"})
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// MaxJSONBody limita a un MiB i corpi JSON ordinari perché i file passano dalle rotte degli allegati.
const MaxJSONBody = 1 << 20

// DecodeJSON legge un corpo JSON rifiutando campi sconosciuti e corpi troppo grandi.
func DecodeJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	return DecodeJSONLimit(w, r, dst, MaxJSONBody)
}

// DecodeJSONLimit applica il limite in byte della rotta e restituisce false dopo aver inviato l’errore al client.
func DecodeJSONLimit(w http.ResponseWriter, r *http.Request, dst any, limit int64) bool {
	if ct := r.Header.Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		WriteProblem(w, r, http.StatusUnsupportedMediaType, "request.content_type", "serve Content-Type: application/json")
		return false
	}
	if err := decodeBody(r, http.MaxBytesReader(w, r.Body, limit), dst); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			WriteProblem(w, r, http.StatusRequestEntityTooLarge, "request.too_large", "corpo della richiesta troppo grande")
		} else {
			WriteProblem(w, r, http.StatusBadRequest, "request.invalid_json", fmt.Sprintf("JSON non valido: %v", err))
		}
		return false
	}
	return true
}

// WriteIndentedJSON mantiene leggibili le esportazioni allegando l’a capo finale.
func WriteIndentedJSON(w http.ResponseWriter, value any) {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(value)
}

// WriteJSONFile serve il documento già serializzato nel formato del produttore.
// T è il tipo usato per produrlo, così il contratto resta visibile anche dopo la codifica.
func WriteJSONFile[T any](w http.ResponseWriter, data []byte) {
	if w.Header().Get("Content-Type") == "" {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
	}
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}
