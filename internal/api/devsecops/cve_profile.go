package devsecops

import (
	"net/http"
	"slices"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/modules/devsecops"
	"regia/internal/platform/audit"
	"regia/internal/platform/auth"
)

var cveFeatures = []string{"inventory", "releases", "changes", "cab", "security_tests", "operations"}

type cveScope struct {
	Features []string `json:"features"`
	Scope    string   `json:"scope"`
	Group    string   `json:"group_id"`
}

// GetCVEProfile riunisce il perimetro di gestione delle CVE, i conteggi delle vulnerabilità e le interruzioni ancora da verificare.
func (s *Server) GetCVEProfile(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	ctx := r.Context()
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		sum, err := devsecops.LoadCVEProfileSummary(ctx, tx)
		if err != nil {
			return nil, err
		}
		scope := cveScope{Scope: sum.Scope, Group: sum.Group, Features: sum.Features}
		gaps, err := devsecops.OpenCVEGaps(ctx, tx)
		return map[string]any{"profile": scope, "open": sum.Open, "unowned": sum.Unowned, "services": sum.Services, "gaps": gaps}, err
	})
}

// SetCVEProfile convalida il gruppo pilota e le dipendenze tra le funzioni prima di applicare il profilo CVE.
func (s *Server) SetCVEProfile(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in cveScope
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	if (in.Scope != "all" && in.Scope != "group" && in.Scope != "off") || (in.Scope == "group") != (in.Group != "") {
		shared.ValidationProblem(w, r, "scope", "scegli un profilo e indica il gruppo solo per il pilota")
		return
	}
	if in.Features == nil {
		in.Features = []string{"inventory"}
	}
	for i, k := range in.Features {
		if !slices.Contains(cveFeatures, k) || slices.Contains(in.Features[:i], k) {
			shared.ValidationProblem(w, r, "features", "funzione non disponibile o ripetuta")
			return
		}
	}
	if slices.Contains(in.Features, "cab") && !slices.Contains(in.Features, "changes") {
		shared.ValidationProblem(w, r, "features", "attiva i change per gestirli nel CAB")
		return
	}
	ctx := r.Context()
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		if in.Scope == "off" {
			if err := devsecops.ClearCVEProfile(ctx, tx); err != nil {
				return nil, err
			}
		} else {
			written, err := devsecops.SetCVEProfile(ctx, tx, in.Group, in.Features)
			if err != nil {
				return nil, err
			}
			if written != 1 {
				return nil, engine.InvalidValue("group_id", "gruppo non disponibile")
			}
		}
		return in, audit.Append(ctx, tx, audit.Event{Action: "tenant.cve_profile", EntityType: "tenant", EntityID: p.TenantID, ActorAccountID: p.AccountID, ActorMemberID: p.MemberID, IP: shared.ClientIP(r), Payload: map[string]any{"scope": in.Scope, "group_id": in.Group, "features": in.Features}})
	})
}
