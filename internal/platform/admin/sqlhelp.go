package admin

import (
	"encoding/json"
	"strings"
	"time"
)

// optionalTrim passa NULL per una stringa vuota o fatta di soli spazi; altrimenti il valore com'è.
func optionalTrim(s string) *string {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	return &s
}

// optionalDays converte i giorni massimi di un ruolo, letti dal database, nel tipo usato dalle regole.
func optionalDays(p *int32) *int {
	if p == nil {
		return nil
	}
	n := int(*p)
	return &n
}

// timeOrZero legge una data che per costruzione della query non è nulla.
func timeOrZero(p *time.Time) time.Time {
	if p == nil {
		return time.Time{}
	}
	return *p
}

// withExtra aggiunge ai dati di un evento di registro chiavi che arrivano dal chiamante (la provenienza di una
// revoca, il token SCIM): l'elenco non è noto a questo pacchetto, per questo il risultato è una mappa.
func withExtra(payload any, extra map[string]any) (map[string]any, error) {
	b, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(b, &fields); err != nil {
		return nil, err
	}
	out := make(map[string]any, len(fields)+len(extra))
	for k, v := range fields {
		out[k] = v
	}
	for k, v := range extra {
		out[k] = v
	}
	return out, nil
}
