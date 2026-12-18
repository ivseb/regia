package api

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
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
		len(p.Modules) == 0 || len(p.Modules) > len(moduleDefs) {
		return false
	}
	for n, k := range p.Modules {
		if _, ok := moduleByKey(k); !ok || slices.Contains(p.Modules[:n], k) {
			return false
		}
	}
	return !slices.Contains(p.Modules, "continuity") || slices.Contains(p.Modules, "architecture")
}

func loadLaunch(ctx context.Context, tx pgx.Tx) (launchDraft, error) {
	d := launchDraft{Plan: launchPlan{Sector: "general", Size: "small", Level: "basic", Access: "local", Modules: []string{"demand"}}}
	err := tx.QueryRow(ctx, "select revision,plan,updated_at from setup_guide").Scan(&d.Revision, &d.Plan, &d.Updated)
	if errors.Is(err, pgx.ErrNoRows) {
		return d, nil
	}
	return d, err
}

func (s *Server) launchRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/setup/assignments", sessionTenant(internalOnly(s.launchTasks)))
	mux.HandleFunc("POST /api/v1/setup/assignments", sessionTenant(internalOnly(s.launchTasks)))
	mux.HandleFunc("POST /api/v1/setup/test-run", can(rbac.TenantAdmin, s.launchTest))
	for _, method := range []string{"GET", "PUT"} {
		mux.HandleFunc(method+" /api/v1/setup/guida", can(rbac.TenantAdmin, s.launchGuide))
	}
}

func staleGuide() error {
	return engine.InvalidCode("validation.avvio.stale", "revision", "Configurazione aggiornata da un altro utente. Ricarica prima di continuare.")
}

func (s *Server) launchGuide(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	ctx := r.Context()
	write := r.Method == http.MethodPut
	var d launchDraft
	if write {
		if !decodeJSON(w, r, &d) {
			return
		}
		if !d.Plan.valid() || d.Revision < 0 {
			validationProblem(w, r, "plan", "Scelte di avvio non valide")
			return
		}
	}
	tenantJSON(s, w, r, p, !write, 200, func(tx pgx.Tx) (any, error) {
		if write {
			tag, err := tx.Exec(ctx, `insert into setup_guide(tenant_id,plan)
 select app_tenant(),$1::jsonb where $2::int=0 or exists(select from setup_guide where revision=$2)
 on conflict(tenant_id) do update set plan=excluded.plan,revision=setup_guide.revision+1,updated_at=now()
 where setup_guide.revision=$2`, d.Plan, d.Revision)
			if err != nil {
				return nil, err
			}
			if tag.RowsAffected() != 1 {
				return nil, staleGuide()
			}
			if err := avvioAudit(ctx, tx, r, p, "avvio.step.guida", map[string]any{"step": d.Plan.Step, "modules": d.Plan.Modules, "revision": d.Revision + 1}); err != nil {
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
		}{saved, s.oidc != nil, !s.auth.PasswordLoginDisabled(), s.adm.inviteMail != nil, strings.HasPrefix(strings.ToLower(s.adm.baseURL), "https://")}, nil
	})
}
