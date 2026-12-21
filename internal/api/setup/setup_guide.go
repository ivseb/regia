package setup

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/modules/setup"
	"regia/internal/platform/auth"
	"regia/internal/platform/rbac"
)

// Le scelte della guida non sono autorizzazioni e non attivano moduli.
// Si applicano soltanto le modifiche esplicite tramite i servizi ordinari.
type launchPlan struct {
	Sector  string   `json:"sector"`
	Size    string   `json:"size"`
	Level   string   `json:"level"`
	Access  string   `json:"access"`
	Modules []string `json:"modules"`
	Step    int      `json:"step"`
}

type launchDraft struct {
	Revision int        `json:"revision"`
	Plan     launchPlan `json:"plan"`
	Updated  *time.Time `json:"updated,omitempty"`
}

func (p launchPlan) valid() bool {
	if p.Step < 0 || p.Step > 5 || !slices.Contains([]string{"general", "finance", "public", "tech"}, p.Sector) ||
		!slices.Contains([]string{"small", "medium", "large"}, p.Size) ||
		!slices.Contains([]string{"basic", "company", "regulated"}, p.Level) ||
		!slices.Contains([]string{"local", "oidc", "scim", "mixed"}, p.Access) ||
		len(p.Modules) == 0 || len(p.Modules) > len(shared.ModuleDefs) {
		return false
	}
	for n, k := range p.Modules {
		if _, ok := shared.ModuleByKey(k); !ok || slices.Contains(p.Modules[:n], k) {
			return false
		}
	}
	return !slices.Contains(p.Modules, "continuity") || slices.Contains(p.Modules, "architecture")
}

func loadLaunch(ctx context.Context, tx pgx.Tx) (launchDraft, error) {
	d := launchDraft{Plan: launchPlan{Sector: "general", Size: "small", Level: "basic", Access: "local", Modules: []string{"demand"}}}
	var err error
	d.Revision, d.Updated, err = setup.ReadGuide(ctx, tx, &d.Plan)
	if errors.Is(err, pgx.ErrNoRows) {
		return d, nil
	}
	return d, err
}

func (s *Server) launchRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/setup/assignments", shared.SessionTenant(shared.InternalOnly(s.launchTasks)))
	mux.HandleFunc("POST /api/v1/setup/assignments", shared.SessionTenant(shared.InternalOnly(s.launchTasks)))
	mux.HandleFunc("POST /api/v1/setup/test-run", shared.Can(rbac.TenantAdmin, s.launchTest))
	for _, method := range []string{"GET", "PUT"} {
		mux.HandleFunc(method+" /api/v1/setup/guida", shared.Can(rbac.TenantAdmin, s.launchGuide))
	}
}

func staleGuide() error {
	return engine.InvalidCode("validation.setup.stale", "revision", "Configurazione aggiornata da un altro utente. Ricarica prima di continuare.")
}

func (s *Server) launchGuide(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	ctx := r.Context()
	write := r.Method == http.MethodPut
	var d launchDraft
	if write {
		if !shared.DecodeJSON(w, r, &d) {
			return
		}
		if !d.Plan.valid() || d.Revision < 0 {
			shared.ValidationProblem(w, r, "plan", "Scelte di avvio non valide")
			return
		}
	}
	shared.TenantJSON(s.State, w, r, p, !write, 200, func(tx pgx.Tx) (any, error) {
		if write {
			n, err := setup.SaveGuide(ctx, tx, d.Plan, d.Revision)
			if err != nil {
				return nil, err
			}
			if n != 1 {
				return nil, staleGuide()
			}
			if err := setupAudit(ctx, tx, r, p, "setup.step.guide", map[string]any{"step": d.Plan.Step, "modules": d.Plan.Modules, "revision": d.Revision + 1}); err != nil {
				return nil, err
			}
		}
		saved, err := loadLaunch(ctx, tx)
		if err != nil {
			return nil, err
		}
		return struct {
			launchDraft
			OIDC  bool `json:"oidc"`
			Local bool `json:"local"`
			Mail  bool `json:"mail"`
			HTTPS bool `json:"https"`
		}{saved, s.OIDC != nil, !s.Auth.PasswordLoginDisabled(), s.Administration.InviteMail != nil, strings.HasPrefix(strings.ToLower(s.Administration.BaseURL), "https://")}, nil
	})
}
