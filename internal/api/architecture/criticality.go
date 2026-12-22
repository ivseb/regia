package architecture

import (
	"net/http"
	"slices"
	"strings"
	"unicode/utf8"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/modules/architecture"
	"regia/internal/platform/audit"
	"regia/internal/platform/auth"
)

// CriticalityLabel è il nome di una criticità; Label vuota = nessun nome dell'azienda.
type CriticalityLabel struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

var criticalityValues = []string{"low", "medium", "high", "critical"}

func (s *Server) criticalityRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/architecture/criticality-labels", shared.InTenant(s.criticalityLabels))
	mux.HandleFunc("PUT /api/v1/architecture/criticality-labels", shared.InTenant(s.setCriticalityLabels))
}

func readCriticalityLabels(r *http.Request, tx pgx.Tx) ([]CriticalityLabel, error) {
	set, err := architecture.CriticalityLabels(r.Context(), tx)
	if err != nil {
		return nil, err
	}
	out := make([]CriticalityLabel, 0, len(criticalityValues))
	for _, k := range criticalityValues {
		out = append(out, CriticalityLabel{Value: k, Label: set[k]})
	}
	return out, nil
}

// criticalityLabels elenca le etichette di criticità delle applicazioni.
func (s *Server) criticalityLabels(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := readCriticalityLabels(r, tx)
		return itemsResponse[CriticalityLabel]{Items: items}, err
	})
}

// setCriticalityLabels salva le etichette di criticità delle applicazioni.
// Serve il permesso di scrittura sull'architettura.
func (s *Server) setCriticalityLabels(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in criticalityLabelsInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		ctx, actor := r.Context(), shared.ActorOf(r, p)
		if !actor.Has(architecture.PermWrite) && !actor.Has("tenant.admin") {
			return nil, engine.ErrForbidden
		}
		seen := map[string]bool{}
		given := map[string]string{}
		for _, it := range in.Items {
			label := strings.Join(strings.Fields(it.Label), " ")
			if !slices.Contains(criticalityValues, it.Value) {
				return nil, engine.InvalidValue("items", "criticità %q inesistente", it.Value)
			}
			if utf8.RuneCountInString(label) > 60 {
				return nil, engine.TooLong("items", 60, "il nome è di al massimo 60 caratteri")
			}
			if label != "" {
				if seen[strings.ToLower(label)] {
					return nil, engine.Duplicate("items", "il nome «%s» è usato due volte", label)
				}
				seen[strings.ToLower(label)] = true
			}
			given[it.Value] = label
		}
		for i, k := range criticalityValues {
			label, ok := given[k]
			if !ok {
				continue
			}
			if label == "" {
				if err := architecture.DeleteCriticalityLabel(ctx, tx, k); err != nil {
					return nil, err
				}
				continue
			}
			if err := architecture.SaveCriticalityLabel(ctx, tx, k, label, i); err != nil {
				return nil, err
			}
		}
		items, err := readCriticalityLabels(r, tx)
		if err != nil {
			return nil, err
		}
		payload := map[string]string{}
		for _, it := range items {
			payload[it.Value] = it.Label
		}
		if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "architecture.criticality_labels", EntityType: "architecture",
			ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, payload); err != nil {
			return nil, err
		}
		return itemsResponse[CriticalityLabel]{Items: items}, nil
	})
}
