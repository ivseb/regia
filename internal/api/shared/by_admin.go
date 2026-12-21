package shared

import (
	"net/http"
	"net/url"

	"regia/internal/engine"
)

// WithReason porta nel contesto la motivazione di un'azione d'ufficio (engine.RecordByAdmin) arrivata con
// l'intestazione X-Regia-Reason, codificata come un parametro di URL: l'interfaccia la chiede quando il
// server risponde validation.by_admin_reason e ripete la richiesta.
func WithReason(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if h := r.Header.Get("X-Regia-Reason"); h != "" {
			if v, err := url.QueryUnescape(h); err == nil {
				r = r.WithContext(engine.WithByAdminReason(r.Context(), v))
			}
		}
		next.ServeHTTP(w, r)
	})
}
