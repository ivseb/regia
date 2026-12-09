package api

import (
	"net/http"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/architecture"
	"regia/internal/platform/audit"
	"regia/internal/platform/auth"
)

// Nomi della criticità delle applicazioni scelti dall'azienda (migrazione 0308, docs/campi.md).
// I valori di sistema (low, medium, high, critical) non cambiano: li usano gli SLA e le regole delle
// vulnerabilità. Cambia solo il nome mostrato.
//
//	GET /api/v1/architecture/criticality-labels   chi legge le applicazioni
//	PUT /api/v1/architecture/criticality-labels   chi gestisce il catalogo (architecture.write); {items: [{value, label}]}
//	                                              un nome vuoto toglie il nome dell'azienda (vale quello di sistema)

// CriticalityLabel è il nome di una criticità; Label vuota = nessun nome dell'azienda.
type CriticalityLabel struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

var criticalityValues = []string{"low", "medium", "high", "critical"}

func (s *Server) criticalityRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/architecture/criticality-labels", inTenant(s.criticalityLabels))
	mux.HandleFunc("PUT /api/v1/architecture/criticality-labels", inTenant(s.setCriticalityLabels))
}

func readCriticalityLabels(r *http.Request, tx pgx.Tx) ([]CriticalityLabel, error) {
	rows, err := tx.Query(r.Context(), `select system_value, label from criticality_labels`)
	if err != nil {
		return nil, err
	}
	set := map[string]string{}
	var v, l string
	if _, err := pgx.ForEachRow(rows, []any{&v, &l}, func() error { set[v] = l; return nil }); err != nil {
		return nil, err
	}
	out := make([]CriticalityLabel, 0, len(criticalityValues))
	for _, k := range criticalityValues {
		out = append(out, CriticalityLabel{Value: k, Label: set[k]})
	}
	return out, nil
}

func (s *Server) criticalityLabels(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := readCriticalityLabels(r, tx)
		return map[string]any{"items": items}, err
	})
}

func (s *Server) setCriticalityLabels(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Items []CriticalityLabel `json:"items"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		ctx, actor := r.Context(), actorOf(r, p)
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
				if _, err := tx.Exec(ctx, `delete from criticality_labels where system_value = $1`, k); err != nil {
					return nil, err
				}
				continue
			}
			if _, err := tx.Exec(ctx, `insert into criticality_labels (tenant_id, system_value, label, ordinal) values (app_tenant(), $1, $2, $3)
				on conflict (tenant_id, system_value) do update set label = excluded.label, ordinal = excluded.ordinal`, k, label, i); err != nil {
				return nil, err
			}
		}
		items, err := readCriticalityLabels(r, tx)
		if err != nil {
			return nil, err
		}
		payload := map[string]any{}
		for _, it := range items {
			payload[it.Value] = it.Label
		}
		if err := audit.Append(ctx, tx, audit.Event{Action: "architecture.criticality_labels", EntityType: "architecture",
			ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP, Payload: payload}); err != nil {
			return nil, err
		}
		return map[string]any{"items": items}, nil
	})
}
